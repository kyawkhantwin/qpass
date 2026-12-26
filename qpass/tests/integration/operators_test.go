package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/modules/counter"
	queue "qpass/internal/modules/queue/application"
	pg "qpass/internal/modules/queue/postgres"
	"qpass/internal/platform/outbox"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type station struct {
	operator, kiosk identity.Principal
	source, target  string
}

func stations(t *testing.T, db *pgxpool.Pool, n int) []station {
	t.Helper()
	exec := func(q string, args ...any) {
		if _, err := db.Exec(t.Context(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	var all []station
	for b := 0; b < min(5, n); b++ {
		branch, source, target := uuid.NewString(), uuid.NewString(), uuid.NewString()
		exec("INSERT INTO branches(id,code,name,timezone) VALUES($1,$2,'Branch','Asia/Yangon')", branch, fmt.Sprintf("B%d", b))
		exec("INSERT INTO services(id,branch_id,name,prefix) VALUES($1,$2,'Lobby','A'),($3,$2,'Transfer','B')", source, branch, target)
		kiosk := identity.Principal{ActorType: "DEVICE", Subject: fmt.Sprintf("kiosk-%d", b), DeviceType: identity.Kiosk, BranchID: branch}
		for i := b; i < n; i += 5 {
			op := identity.Principal{ActorType: "USER", Role: identity.Operator, Subject: uuid.NewString(), BranchID: branch}
			id := uuid.NewString()
			exec("INSERT INTO users(id,branch_id,username,display_name,password_hash,role) VALUES($1,$2,$3,'Operator','unused','OPERATOR')", op.Subject, branch, fmt.Sprintf("op%d", i))
			exec("INSERT INTO counters(id,branch_id,user_id,code,name,status) VALUES($1,$2,$3,$4,'Desk','OPEN')", id, branch, op.Subject, fmt.Sprintf("C%d", i))
			exec("INSERT INTO counter_services VALUES($1,$2,$3)", branch, id, source)
			all = append(all, station{op, kiosk, source, target})
		}
	}
	return all
}

func TestConcurrentOperators(t *testing.T) {
	for _, n := range []int{10, 50, 100} {
		if n > 10 && os.Getenv("QPASS_LOAD") != "1" {
			continue
		}
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			db, dispose := setupTestDB(t)
			defer dispose()
			desks := stations(t, db, n)
			route := outbox.Route{Mode: "shadow"}
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: route}, Logger: log}
			ctr := counter.Service{Repo: counter.Postgres{DB: db, Delivery: route, Logger: log}}
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			var wg sync.WaitGroup
			var claimed sync.Map
			times := make(chan time.Duration, n)
			gate := make(chan struct{})
			for i, d := range desks {
				wg.Go(func() {
					<-gate
					check := func(err error) bool {
						if err != nil {
							t.Errorf("desk %d: %v", i, err)
							return false
						}
						return true
					}
					if _, err := svc.GenerateTicket(ctx, d.kiosk, "", d.source, uuid.NewString(), i%101); !check(err) {
						return
					}
					op := d.operator
					before := time.Now()
					r, err := svc.CallNext(ctx, op, uuid.NewString())
					times <- time.Since(before)
					if !check(err) || r.Ticket == nil {
						t.Errorf("desk %d: no ticket", i)
						return
					}
					id := r.Ticket.ID
					if _, exists := claimed.LoadOrStore(id, true); exists || r.Ticket.BranchID != op.BranchID {
						t.Error("duplicate or wrong branch")
						return
					}
					switch i % 4 {
					case 0:
						_, err = svc.Recall(ctx, op, id, uuid.NewString())
						if !check(err) {
							return
						}
						_, err = svc.Start(ctx, op, id, uuid.NewString())
						if !check(err) {
							return
						}
						_, err = svc.Complete(ctx, op, id, uuid.NewString())
					case 1:
						_, err = svc.Skip(ctx, op, id, uuid.NewString())
					case 2:
						_, err = svc.Transfer(ctx, op, id, d.target, "transfer", uuid.NewString())
					case 3:
						_, err = svc.Start(ctx, op, id, uuid.NewString())
						if !check(err) {
							return
						}
						_, err = svc.Complete(ctx, op, id, uuid.NewString())
					}
					if !check(err) {
						return
					}
					for _, change := range []func(context.Context, identity.Principal) (counter.Counter, error){ctr.Pause, ctr.Resume, ctr.Close, ctr.Open} {
						if _, err = change(ctx, op); !check(err) {
							return
						}
					}
				})
			}
			start := time.Now()
			close(gate)
			wg.Wait()
			close(times)
			var waits []time.Duration
			for d := range times {
				waits = append(waits, d)
			}
			if len(waits) != n {
				t.Fatal("missing calls")
			}
			slices.Sort(waits)
			t.Logf("operators=%d total=%v call p50=%v p95=%v pool connections=%d waits=%d", n, time.Since(start), waits[(n-1)/2], waits[(95*n-1)/100], db.Stat().TotalConns(), db.Stat().EmptyAcquireCount())
			var missing, active, counters int
			err := db.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM (SELECT id FROM queue_events UNION ALL SELECT id FROM counter_status_events) history
 LEFT JOIN realtime_outbox o ON o.event_id=history.id WHERE o.event_id IS NULL),
 (SELECT count(*) FROM queue_tickets WHERE status IN ('CALLED','SERVING')),
 (SELECT count(*) FROM counter_status_events)`).Scan(&missing, &active, &counters)
			if err != nil || missing != 0 || active != 0 || counters != 4*n {
				t.Fatal(err, missing, active, counters)
			}
		})
	}
}

func TestCommandReplayAndConflicts(t *testing.T) {
	db, dispose := setupTestDB(t)
	defer dispose()
	d := stations(t, db, 1)[0]
	ctx := t.Context()
	svc := queue.Service{Repo: pg.Repository{DB: db, Delivery: outbox.Route{Mode: "shadow"}}, Logger: slog.Default()}
	result, err := svc.GenerateTicket(ctx, d.kiosk, "", d.source, uuid.NewString(), 1)
	if err != nil {
		t.Fatal(err)
	}
	key, id, op := uuid.NewString(), result.Ticket.ID, d.operator
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			r, err := svc.CallNext(ctx, op, key)
			if err != nil || r.Ticket == nil || r.Ticket.ID != id {
				t.Error("call replay", err)
			}
		})
	}
	wg.Wait()
	if _, err := svc.Recall(ctx, op, id, key); !errors.Is(err, apperror.Conflict("IDEMPOTENCY_CONFLICT", "")) {
		t.Fatal("key collision", err)
	}
	recall := uuid.NewString()
	for _, k := range []string{recall, recall, uuid.NewString()} {
		if _, err := svc.Recall(ctx, op, id, k); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Start(ctx, op, id, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	outcomes := make(chan error, 3)
	wg.Go(func() { _, err := svc.Transfer(ctx, op, id, d.target, "transfer", uuid.NewString()); outcomes <- err })
	wg.Go(func() { _, err := svc.Complete(ctx, op, id, uuid.NewString()); outcomes <- err })
	wg.Go(func() { _, err := svc.Skip(ctx, op, id, uuid.NewString()); outcomes <- err })
	wg.Wait()
	close(outcomes)
	success := 0
	for err := range outcomes {
		if err == nil {
			success++
		} else if !errors.Is(err, apperror.Conflict("INVALID_TICKET_TRANSITION", "")) && !errors.Is(err, apperror.Forbidden("")) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("conflicting mutations", success)
	}
	r, err := svc.CallNext(ctx, op, key)
	if err != nil || r.Ticket == nil || r.Ticket.Status != "CALLED" || r.Ticket.ID != id {
		t.Fatal("lost original response", err)
	}
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM realtime_outbox").Scan(&count); err != nil || count != 6 {
		t.Fatal("receipt replay produced extra events", count, err)
	}
}
