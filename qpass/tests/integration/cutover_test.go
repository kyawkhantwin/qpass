package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	queue "qpass/internal/modules/queue/application"
	pg "qpass/internal/modules/queue/postgres"
	"qpass/internal/platform/config"
	"qpass/internal/platform/messaging"
	"qpass/internal/platform/outbox"
	"qpass/internal/platform/realtime"
)

func TestCoordinatedCutover(t *testing.T) {
	if os.Getenv("QPASS_TEST_NATS_URL") == "" {
		t.Skip("dedicated broker required")
	}
	db, dispose := setupTestDB(t)
	defer dispose()
	actor, id := fixture(t, db)
	for i, mode := range []string{"local", "shadow", "jetstream", "local", "jetstream"} {
		t.Run(mode, func(t *testing.T) {
			cfg := config.Messaging{Mode: mode, Epoch: uuid.NewString(), Password: os.Getenv("QPASS_TEST_NATS_PASSWORD"), URL: os.Getenv("QPASS_TEST_NATS_URL"), Stream: "QPASS_TEST", Replicas: 1, Age: time.Hour, Window: time.Second, Bytes: 1 << 24, Ack: 5 * time.Second, Timeout: time.Second, Connect: 3 * time.Second, Workers: 2, Batch: 16, Poll: 50 * time.Millisecond, Retain: time.Hour, Attempts: 4}
			if mode == "local" {
				cfg.URL = ""
			}
			hub := realtime.NewHub(10)
			ch := make(chan []byte, 8)
			hub.Register(&realtime.Client{BranchID: actor.BranchID, Room: realtime.DisplayRoom(actor.BranchID), Send: ch})
			broker := messaging.New(db, cfg, slog.Default(), hub)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); broker.Run(ctx) }()
			defer func() { cancel(); <-done }()
			deadline := time.Now().Add(8 * time.Second)
			for {
				w := httptest.NewRecorder()
				broker.Health(w, httptest.NewRequest("GET", "/", nil))
				if w.Code == 200 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("subscription unavailable")
				}
				time.Sleep(50 * time.Millisecond)
			}
			svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: outbox.Route{Mode: mode, Epoch: cfg.Epoch}}, Publisher: broker.Direct(), Logger: slog.Default()}
			if _, err := svc.GenerateTicket(ctx, actor, "", id, uuid.NewString(), 0); err != nil {
				t.Fatal(err)
			}
			select {
			case raw := <-ch:
				var m realtime.Message
				if json.Unmarshal(raw, &m) != nil || m.BranchRevision != int64(i+1) {
					t.Fatal("wrong revision", m.BranchRevision)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("missing event")
			}
			state, err := svc.DisplayState(ctx, actor, "")
			if err != nil || state.TotalWaiting != i+1 || state.BranchRevision != int64(i+1) {
				t.Fatal("incorrect cutover state", err)
			}
			time.Sleep(200 * time.Millisecond)
			if len(ch) != 0 {
				t.Fatal("duplicate delivery")
			}
		})
	}
	var tickets, audits, rows int
	err := db.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM queue_tickets),(SELECT count(*) FROM queue_events),(SELECT count(*) FROM realtime_outbox)").Scan(&tickets, &audits, &rows)
	if err != nil || tickets != 5 || audits != 5 || rows != 3 {
		t.Fatal(tickets, audits, rows, err)
	}
}
