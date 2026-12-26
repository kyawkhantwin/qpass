package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"qpass/internal/shared/apperror"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	queue "qpass/internal/modules/queue/application"
	pg "qpass/internal/modules/queue/postgres"
	"qpass/internal/platform/config"
	"qpass/internal/platform/messaging"
	"qpass/internal/platform/outbox"
	"qpass/internal/platform/realtime"
	"qpass/internal/shared/identity"
)

// Disconnect only this test's API. The broker and its persisted stream stay intact.
func TestBrokerRecovery(t *testing.T) {
	raw := os.Getenv("QPASS_TEST_NATS_URL")
	if raw == "" {
		t.Skip("dedicated test broker required")
	}
	target, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var up atomic.Bool
	var links sync.Map
	go func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			if !up.Load() {
				client.Close()
				continue
			}
			server, err := net.DialTimeout("tcp", target.Host, time.Second)
			if err != nil {
				client.Close()
				continue
			}
			links.Store(client, server)
			go func() {
				defer links.Delete(client)
				defer server.Close()
				defer client.Close()
				io.Copy(server, client)
			}()
			go func() { defer client.Close(); io.Copy(client, server) }()
		}
	}()
	db, dispose := setupTestDB(t)
	defer dispose()
	actor, id := fixture(t, db)
	ctx, stop := context.WithCancel(t.Context())
	op := identity.Principal{ActorType: "USER", Role: identity.Operator, Subject: uuid.NewString(), BranchID: actor.BranchID}
	counter, targetID := uuid.NewString(), uuid.NewString()
	exec := func(q string, args ...any) {
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,branch_id,username,display_name,password_hash,role) VALUES($1,$2,'operator','Operator','unused','OPERATOR')", op.Subject, actor.BranchID)
	exec("INSERT INTO counters(id,branch_id,user_id,code,name,status) VALUES($1,$2,$3,'A','A','OPEN')", counter, actor.BranchID, op.Subject)
	exec("INSERT INTO counter_services VALUES($1,$2,$3)", actor.BranchID, counter, id)
	exec("INSERT INTO services(id,branch_id,name,prefix) VALUES($1,$2,'Transfer','B')", targetID, actor.BranchID)
	cfg := config.Messaging{URL: "nats://" + l.Addr().String(), Password: os.Getenv("QPASS_TEST_NATS_PASSWORD"), Stream: "QPASS_TEST", Mode: "jetstream", Epoch: "recovery", Replicas: 1, Age: time.Hour, Window: time.Second, Bytes: 1 << 24, Ack: 5 * time.Second, Timeout: time.Second, Connect: time.Second, Workers: 2, Batch: 16, Poll: 50 * time.Millisecond, Retain: time.Hour, Attempts: 4}
	h := realtime.NewHub(10)
	events := make(chan []byte, 64)
	h.Register(&realtime.Client{BranchID: actor.BranchID, Room: realtime.DisplayRoom(actor.BranchID), Send: events})
	s := messaging.New(db, cfg, slog.Default(), h)
	var wg sync.WaitGroup
	wg.Go(func() { s.Run(ctx) })
	defer func() { stop(); wg.Wait() }()
	svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: outbox.Route{Mode: cfg.Mode, Epoch: cfg.Epoch}}, Logger: slog.Default()}
	issue := func(priority int) string {
		r, err := svc.GenerateTicket(ctx, actor, "", id, uuid.NewString(), priority)
		if err != nil {
			t.Fatal(err)
		}
		return r.Ticket.ID
	}
	healthy := func() bool {
		w := httptest.NewRecorder()
		s.Health(w, httptest.NewRequest("GET", "/", nil))
		return w.Code == 200
	}
	wait := func(f func() bool) {
		deadline := time.Now().Add(15 * time.Second)
		for !f() {
			if time.Now().After(deadline) {
				t.Fatal("recovery timeout")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	drained := func() bool {
		var pending int
		return db.QueryRow(ctx, "SELECT count(*) FROM realtime_outbox WHERE status!='PUBLISHED'").Scan(&pending) == nil && pending == 0 && healthy()
	}
	low := issue(1)
	if healthy() {
		t.Fatal("broker unavailable at startup")
	}
	up.Store(true)
	wait(drained)
	up.Store(false)
	links.Range(func(k, v any) bool { k.(net.Conn).Close(); v.(net.Conn).Close(); return true })
	wait(func() bool { return !healthy() })
	locked, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Rollback(ctx)
	if _, err = locked.Exec(ctx, "SELECT id FROM queue_tickets FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.CallNext(ctx, op, ""); err != nil || r.Result != "QUEUE_EMPTY" {
		t.Fatal("expected temporary empty queue", r, err)
	}
	if err = locked.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	high := issue(99)
	call := func(want string) {
		r, err := svc.CallNext(ctx, op, "")
		if err != nil || r.Ticket == nil || r.Ticket.ID != want {
			t.Fatalf("call %+v %v", r, err)
		}
	}
	call(high)
	if _, err := svc.CallNext(ctx, op, ""); !errors.Is(err, apperror.Conflict("COUNTER_BUSY", "")) {
		t.Fatal("busy counter", err)
	}
	if _, err := svc.Recall(ctx, op, high, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Skip(ctx, op, high, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Requeue(ctx, op, high, ""); err != nil {
		t.Fatal(err)
	}
	call(high)
	if _, err := svc.Start(ctx, op, high, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete(ctx, op, high, ""); err != nil {
		t.Fatal(err)
	}
	call(low)
	if _, err := svc.Transfer(ctx, op, low, targetID, "test", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel(ctx, op, "", low, "test", ""); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	up.Store(true)
	wait(drained)
	t.Log("outage recovery", time.Since(start))
	time.Sleep(200 * time.Millisecond)
	if len(events) != 0 {
		t.Fatal("historical delivery", len(events))
	}
	next := issue(10)
	call(next)
	if _, err := svc.Recall(ctx, op, next, ""); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return len(events) >= 3 })
	var last string
	for _, kind := range []string{"queue.ticket.created", "queue.ticket.called", "queue.ticket.recalled"} {
		var m realtime.Message
		if json.Unmarshal(<-events, &m) != nil || m.Type != kind || m.EventID == last {
			t.Fatal("unexpected live event", m.Type)
		}
		last = m.EventID
	}
	// Model a permanently unpublishable message. A failed predecessor must
	// not prevent unrelated committed events from progressing.
	exec("INSERT INTO realtime_outbox(event_id,branch_id,subject,payload,attempts) VALUES(gen_random_uuid(),$1,'qpass.branch.invalid',to_jsonb(repeat('a',67000)),3)", actor.BranchID)
	wait(func() bool {
		var n int
		return db.QueryRow(ctx, "SELECT count(*) FROM realtime_outbox WHERE status='FAILED' AND attempts=4").Scan(&n) == nil && n == 1
	})
	issue(1)
	wait(func() bool { return len(events) == 1 })
	if healthy() {
		t.Fatal("failed publication hidden")
	}
}
