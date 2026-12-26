package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	queue "qpass/internal/modules/queue/application"
	pg "qpass/internal/modules/queue/postgres"
	"qpass/internal/platform/config"
	"qpass/internal/platform/messaging"
	"qpass/internal/platform/outbox"
	"qpass/internal/platform/realtime"
	"qpass/internal/shared/identity"
)

func fixture(t testing.TB, db *pgxpool.Pool) (identity.Principal, string) {
	b, id := uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(t.Context(), "INSERT INTO branches(id,code,name,timezone) VALUES($1,'YGN','Yangon','Asia/Yangon')", b); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(t.Context(), "INSERT INTO services(id,branch_id,name,prefix) VALUES($1,$2,'Test','A')", id, b); err != nil {
		t.Fatal(err)
	}
	return identity.Principal{ActorType: "DEVICE", DeviceType: "KIOSK", Subject: "kiosk-ygn", BranchID: b, DeviceRevision: "v1", ExpiresAt: time.Now().Add(time.Hour)}, id
}
func TestAtomicDelivery(t *testing.T) {
	db, dispose := setupTestDB(t)
	defer dispose()
	actor, id := fixture(t, db)
	ctx := t.Context()
	svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: outbox.Route{Mode: "shadow"}}, Logger: slog.Default()}
	exec := func(sql string) {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("ALTER TABLE realtime_outbox ADD CONSTRAINT forced CHECK(false)")
	req := uuid.NewString()
	if _, err := svc.GenerateTicket(ctx, actor, "", id, req, 10); err == nil {
		t.Fatal("outbox failure ignored")
	}
	exec("ALTER TABLE realtime_outbox DROP CONSTRAINT forced")
	first, err := svc.GenerateTicket(ctx, actor, "", id, req, 10)
	if err != nil || !first.Created || first.Ticket.TicketNumber != "A-0001" {
		t.Fatalf("rollback: %+v %v", first, err)
	}
	replay, err := svc.GenerateTicket(ctx, actor, "", id, req, 95)
	if err != nil || replay.Created || replay.Ticket.ID != first.Ticket.ID || replay.Ticket.Priority != 10 {
		t.Fatalf("priority replay: %+v %v", replay, err)
	}
	var count int
	if err = db.QueryRow(ctx, "SELECT count(*) FROM realtime_outbox JOIN queue_events ON id=event_id").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	exec("UPDATE services SET last_number=3000")
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := svc.ResetServiceSequence(ctx, actor, "", id); err != nil {
			t.Error(err)
		}
	})
	for range 10 {
		wg.Go(func() {
			if _, err := svc.GenerateTicket(ctx, actor, "", id, uuid.NewString(), 0); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err = db.QueryRow(ctx, "SELECT count(DISTINCT (sequence_batch,ticket_number)) FROM queue_tickets").Scan(&count); err != nil || count != 11 {
		t.Fatal(count, err)
	}
	a, b := realtime.NewSharedTicketStore(db, time.Minute, 5), realtime.NewSharedTicketStore(db, time.Minute, 5)
	token, _, ok := a.Issue(actor, actor.BranchID)
	if !ok {
		t.Fatal("issue")
	}
	winners := make(chan realtime.ConnectionTicket, 2)
	for _, store := range []*realtime.TicketStore{a, b} {
		wg.Go(func() {
			if ticket, ok := store.Consume(token); ok {
				winners <- ticket
			}
		})
	}
	wg.Wait()
	if len(winners) != 1 || (<-winners).Principal.DeviceRevision != "v1" {
		t.Fatal("connection ticket binding or reuse")
	}
}

func TestJetStreamBroadcast(t *testing.T) {
	url := os.Getenv("QPASS_TEST_NATS_URL")
	if url == "" {
		t.Skip("requires dedicated disposable NATS")
	}
	db, dispose := setupTestDB(t)
	defer dispose()
	actor, id := fixture(t, db)
	cfg := config.Messaging{URL: url, Password: os.Getenv("QPASS_TEST_NATS_PASSWORD"), Stream: "QPASS_TEST", Mode: "jetstream", Epoch: "pilot", Replicas: 1, Age: time.Hour, Window: time.Second, Bytes: 1 << 24, Ack: 5 * time.Second, Timeout: time.Second, Connect: 3 * time.Second, Workers: 2, Batch: 16, Poll: 50 * time.Millisecond, Retain: time.Hour, Attempts: 4}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	defer func() { stop(); wg.Wait() }()
	room := func(h *realtime.Hub, b string) chan []byte {
		ch := make(chan []byte, 512)
		if !h.Register(&realtime.Client{BranchID: b, Room: realtime.DisplayRoom(b), Send: ch}) {
			t.Fatal("register")
		}
		return ch
	}
	var replicas []*messaging.Service
	var tvs []chan []byte
	var quiet []chan []byte
	for _, mode := range []string{"jetstream", "jetstream", "shadow"} {
		c := cfg
		c.Mode = mode
		h := realtime.NewHub(10)
		ch := room(h, actor.BranchID)
		if mode == "shadow" {
			quiet = append(quiet, ch)
		} else {
			tvs = append(tvs, ch)
		}
		quiet = append(quiet, room(h, uuid.NewString()))
		s := messaging.New(db, c, slog.Default(), h)
		replicas = append(replicas, s)
		wg.Go(func() { s.Run(ctx) })
		deadline := time.Now().Add(8 * time.Second)
		for {
			w := httptest.NewRecorder()
			s.Health(w, httptest.NewRequest("GET", "/", nil))
			if w.Code == 200 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("broker startup")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	issue := func(mode, epoch string) {
		svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: outbox.Route{Mode: mode, Epoch: epoch}}, Logger: slog.Default()}
		if _, err := svc.GenerateTicket(ctx, actor, "", id, uuid.NewString(), 0); err != nil {
			t.Fatal(err)
		}
	}
	if replicas[0].Direct() != nil || replicas[2].Direct() == nil {
		t.Fatal("invalid direct delivery route")
	}
	issue("shadow", "")
	issue("jetstream", "old")
	start := time.Now()
	for range 8 {
		issue("jetstream", "pilot")
	}
	for _, ch := range tvs {
		for i := 3; i <= 10; i++ {
			select {
			case raw := <-ch:
				var m realtime.Message
				if json.Unmarshal(raw, &m) != nil || m.BranchRevision != int64(i) || m.Type != "queue.ticket.created" {
					t.Fatalf("unexpected message %s", raw)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("delivery timeout", i)
			}
		}
	}
	t.Log("8 creations to both hubs", time.Since(start))
	// Simulate a worker dying after storage, with the broker dedup window already elapsed.
	time.Sleep(1200 * time.Millisecond)
	if _, err := db.Exec(ctx, "UPDATE realtime_outbox SET status='PROCESSING',available_at=now(),lease=gen_random_uuid(),published_at=NULL WHERE revision=10"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM realtime_outbox WHERE status='PUBLISHED' AND (revision!=10 OR attempts>=2)").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 10 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lease recovery", n)
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	for _, ch := range append(tvs, quiet...) {
		if len(ch) > 0 {
			t.Fatal("duplicate, shadow delivery or cross-branch leak")
		}
	}

	if os.Getenv("QPASS_LOAD") == "1" {
		svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: outbox.Route{Mode: "jetstream", Epoch: "pilot"}}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
		var writers sync.WaitGroup
		const total = 100
		times := make(chan time.Duration, total)
		begin := time.Now()
		for range 5 {
			writers.Go(func() {
				for range total / 5 {
					started := time.Now()
					if _, err := svc.GenerateTicket(ctx, actor, "", id, uuid.NewString(), 0); err != nil {
						t.Error(err)
						return
					}
					times <- time.Since(started)
				}
			})
		}
		writers.Wait()
		elapsed := time.Since(begin)
		close(times)
		var latency []time.Duration
		for d := range times {
			latency = append(latency, d)
		}
		if len(latency) != total {
			t.Fatal("creation loss")
		}
		slices.Sort(latency)
		t.Logf("5 simulated kiosks, %d tickets, %.1f tickets/s, p50 %v, p95 %v", total, total/elapsed.Seconds(), latency[49], latency[94])
		timeout := time.After(12 * time.Second)
		for _, ch := range tvs {
			for i := 11; i <= 110; i++ {
				select {
				case raw := <-ch:
					var m realtime.Message
					if json.Unmarshal(raw, &m) != nil || m.BranchRevision != int64(i) {
						t.Fatal("delivery order", m.BranchRevision, i)
					}
				case <-timeout:
					t.Fatal("delivery timeout", i)
				}
			}
		}
		t.Log("both hubs caught up after", time.Since(begin))
	}
}
