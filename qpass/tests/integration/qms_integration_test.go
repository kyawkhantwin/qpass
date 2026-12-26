package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/modules/auth"
	"qpass/internal/modules/branch"
	"qpass/internal/modules/counter"
	queueapp "qpass/internal/modules/queue/application"
	"qpass/internal/modules/queue/domain"
	queuehttp "qpass/internal/modules/queue/http"
	queuepostgres "qpass/internal/modules/queue/postgres"
	"qpass/internal/modules/report"
	"qpass/internal/modules/service"
	"qpass/internal/modules/user"
	"qpass/internal/platform/config"
	"qpass/internal/platform/database"
	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/outbox"
	"qpass/internal/platform/realtime"
	"qpass/internal/platform/security"
	"qpass/internal/platform/validation"
	"qpass/internal/shared/identity"
)

func setupTestDB(t testing.TB) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv("QPASS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("QPASS_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{"qpass_int_" + strings.ReplaceAll(uuid.NewString(), "-", "")}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 30
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}

	migrations, err := filepath.Glob("../../migrations/qms/*.sql")
	if err != nil || len(migrations) == 0 {
		db.Close()
		admin.Close()
		t.Fatalf("migration files: %v, %v", migrations, err)
	}
	for _, path := range migrations {
		body, err := os.ReadFile(path)
		if err != nil {
			db.Close()
			admin.Close()
			t.Fatal(err)
		}
		up, _, ok := strings.Cut(string(body), "-- +goose Down")
		if !ok {
			db.Close()
			admin.Close()
			t.Fatalf("missing goose down marker in %s", path)
		}
		if _, err := db.Exec(ctx, up); err != nil {
			db.Close()
			admin.Close()
			t.Fatal(err)
		}
	}

	cleanup := func() {
		db.Close()
		cCtx, cCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cCancel()
		_, _ = admin.Exec(cCtx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}
	return db, cleanup
}

type testClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *testClock) Get() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

func (c *testClock) Set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}

func TestQMSEndToEndAndConcurrency(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	passwords := security.NewPasswords(19456, 2, 1, 4)
	const password = "test password fixture only"
	hash, err := passwords.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}

	// Seed super admin and branch + kiosk + TV devices.
	superID := uuid.NewString()
	if _, err := db.Exec(ctx, "INSERT INTO users(id,username,display_name,password_hash,role) VALUES($1,'root-admin','Root',$2,'SUPER_ADMIN')", superID, hash); err != nil {
		t.Fatal(err)
	}
	ygnID := uuid.NewString()
	mdyID := uuid.NewString()
	if _, err := db.Exec(ctx, "INSERT INTO branches(id,code,name,timezone) VALUES($1,'YGN','Yangon','Asia/Yangon'),($2,'MDY','Mandalay','Asia/Yangon')", ygnID, mdyID); err != nil {
		t.Fatal(err)
	}

	deviceFile := filepath.Join(t.TempDir(), "devices.json")
	devJSON, _ := json.Marshal(map[string]any{
		"devices": []auth.Device{
			{ID: "kiosk-ygn", Type: identity.Kiosk, Branch: ygnID, Hash: hash, Active: true},
			{ID: "tv-ygn", Type: identity.TV, Branch: ygnID, Hash: hash, Active: true},
		},
	})
	if err := os.WriteFile(deviceFile, devJSON, 0600); err != nil {
		t.Fatal(err)
	}

	tokens := security.Tokens{Key: bytes.Repeat([]byte{7}, 32), Issuer: "qms-test", Audience: "qms-api", Now: time.Now}
	authSvc, err := auth.New(ctx, auth.Postgres{DB: db}, passwords, tokens, deviceFile, 15*time.Minute, time.Hour, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	clk := &testClock{now: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)} // 16:30 Yangon
	val := validation.New()
	limiter := httpapi.NewRateLimiter(10000, time.Minute)
	hub := realtime.NewHub(100)
	defer hub.Shutdown(context.Background())
	tickets := realtime.NewSharedTicketStore(db, 30*time.Second, 1000)
	cfg := config.Config{
		QueryTimeout:              5 * time.Second,
		MaxBodyBytes:              1 << 20,
		WSPingInterval:            25 * time.Second,
		WSWriteTimeout:            5 * time.Second,
		WSPingTimeout:             5 * time.Second,
		WSReadLimit:               4096,
		WSSendBuffer:              64,
		WSTicketTTL:               30 * time.Second,
		WSMaxConnectionsPerBranch: 100,
	}

	mux := http.NewServeMux()
	guard := auth.Register(mux, authSvc, logger, 5*time.Second, cfg.MaxBodyBytes, true)
	branch.Register(mux, guard.Require, branch.Service{Repo: branch.Postgres{DB: db}}, logger, cfg.MaxBodyBytes)
	user.Register(mux, guard.Require, user.Service{Repo: user.Postgres{DB: db, Logger: logger}, Passwords: passwords}, val, logger, cfg.MaxBodyBytes)
	service.Register(mux, guard.Require, service.Service{Repo: service.Postgres{DB: db, Logger: logger}}, val, logger, cfg.MaxBodyBytes)
	counter.Register(mux, guard.Require, counter.Service{Repo: counter.Postgres{DB: db, Logger: logger, Delivery: outbox.Route{Mode: "shadow"}}}, val, logger, cfg.MaxBodyBytes)
	qSvc := queueapp.Service{
		Repo:      queuepostgres.Repository{DB: db, Logger: logger, Delivery: outbox.Route{Mode: "shadow"}},
		Publisher: realtime.Publisher{Hub: hub},
		Logger:    logger,
		Now:       clk.Get,
	}
	queuehttp.NewHandler(qSvc, val, logger, limiter, cfg.MaxBodyBytes).Register(mux, guard.Require)
	report.Register(mux, guard.Require, report.Service{Repo: report.Postgres{DB: db, Logger: logger}, Now: clk.Get}, limiter, logger)
	realtime.NewHandler(hub, tickets, authSvc, limiter, logger, cfg).Register(mux, guard.Require)

	srv := httptest.NewServer(httpapi.Middleware(mux, logger))
	defer srv.Close()

	_, superToken, err := authSvc.Login(ctx, "root-admin", password)
	if err != nil {
		t.Fatal(err)
	}
	_, kioskToken, err := authSvc.DeviceLogin(ctx, "kiosk-ygn", password)
	if err != nil {
		t.Fatal(err)
	}
	_, tvToken, err := authSvc.DeviceLogin(ctx, "tv-ygn", password)
	if err != nil {
		t.Fatal(err)
	}

	doReq := func(method, path, token string, body any) (int, []byte) {
		t.Helper()
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		for {
			req, _ := http.NewRequestWithContext(ctx, method, srv.URL+path, bytes.NewReader(raw))
			if body != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Error(err)
				return 0, nil
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			// A rate-limited request never reaches the operation. Replay the same payload
			// so the test measures database concurrency without disabling the limiter.
			if resp.StatusCode != http.StatusTooManyRequests {
				return resp.StatusCode, b
			}
			select {
			case <-ctx.Done():
				return resp.StatusCode, b
			case <-time.After(time.Second):
			}
		}
	}

	// Create services in Yangon and Mandalay.
	code, rawSvcA := doReq("POST", "/api/v1/admin/services", superToken, map[string]any{
		"branch_id": ygnID, "name": "Registration", "prefix": "A", "display_order": 1,
	})
	if code != 201 {
		t.Fatalf("create service A: %d %s", code, rawSvcA)
	}
	var svcAResp struct{ Data service.QueueService }
	_ = json.Unmarshal(rawSvcA, &svcAResp)
	svcA := svcAResp.Data.ID

	code, rawSvcB := doReq("POST", "/api/v1/admin/services", superToken, map[string]any{
		"branch_id": ygnID, "name": "Cashier", "prefix": "B", "display_order": 2,
	})
	if code != 201 {
		t.Fatalf("create service B: %d %s", code, rawSvcB)
	}
	var svcBResp struct{ Data service.QueueService }
	_ = json.Unmarshal(rawSvcB, &svcBResp)
	svcB := svcBResp.Data.ID

	// Test 1: 100 concurrent ticket generations produce 100 unique ticket numbers.
	t.Run("100 concurrent ticket generations", func(t *testing.T) {
		var wg sync.WaitGroup
		nums := make(chan string, 100)
		for i := 0; i < 100; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, b := doReq("POST", "/api/v1/kiosk/tickets", kioskToken, map[string]any{
					"service_id": svcA,
					"request_id": uuid.NewString(),
				})
				if c != 201 {
					t.Errorf("expected 201, got %d: %s", c, b)
					return
				}
				var r struct{ Data domain.Ticket }
				_ = json.Unmarshal(b, &r)
				nums <- r.Data.TicketNumber
			}()
		}
		wg.Wait()
		close(nums)
		seen := make(map[string]struct{})
		for n := range nums {
			seen[n] = struct{}{}
		}
		if len(seen) != 100 {
			t.Fatalf("expected 100 unique ticket numbers, got %d", len(seen))
		}
	})

	// Test 2: 20 concurrent idempotent replays produce exactly 1 ticket.
	t.Run("20 idempotent replays", func(t *testing.T) {
		idemReqID := uuid.NewString()
		var wg sync.WaitGroup
		var created201, replay200 atomic.Int32
		ids := make(chan string, 20)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, b := doReq("POST", "/api/v1/kiosk/tickets", kioskToken, map[string]any{
					"service_id": svcA,
					"request_id": idemReqID,
				})
				switch c {
				case 201:
					created201.Add(1)
				case 200:
					replay200.Add(1)
				default:
					t.Errorf("unexpected status %d: %s", c, b)
					return
				}
				var r struct{ Data domain.Ticket }
				_ = json.Unmarshal(b, &r)
				ids <- r.Data.ID
			}()
		}
		wg.Wait()
		close(ids)
		if created201.Load() != 1 || replay200.Load() != 19 {
			t.Fatalf("got created=%d, replay=%d, want 1 and 19", created201.Load(), replay200.Load())
		}
		first := <-ids
		for id := range ids {
			if id != first {
				t.Fatalf("idempotency returned different ticket IDs: %s vs %s", first, id)
			}
		}
		// Reuse with different service -> 409 IDEMPOTENCY_CONFLICT.
		c, _ := doReq("POST", "/api/v1/kiosk/tickets", kioskToken, map[string]any{
			"service_id": svcB,
			"request_id": idemReqID,
		})
		if c != 409 {
			t.Fatalf("expected 409 on idempotency conflict, got %d", c)
		}
	})

	// Test 3: 10 counters calling simultaneously claim 10 distinct tickets,
	// and 20 simultaneous Call Next on same counter claim at most 1 active ticket.
	t.Run("10 counters simultaneous call-next and same-counter concurrency", func(t *testing.T) {
		opTokens := make([]string, 10)
		for i := 0; i < 10; i++ {
			uname := "op" + string(rune('a'+i)) + "123"
			c, ub := doReq("POST", "/api/v1/admin/users", superToken, map[string]any{
				"username": uname, "display_name": "Op", "password": password, "role": identity.Operator, "branch_id": ygnID,
			})
			if c != 201 {
				t.Fatalf("create op: %d %s", c, ub)
			}
			var ur struct{ Data user.User }
			_ = json.Unmarshal(ub, &ur)

			c, cb := doReq("POST", "/api/v1/admin/counters", superToken, map[string]any{
				"branch_id": ygnID, "code": "C" + string(rune('0'+i)), "name": "Counter",
			})
			if c != 201 {
				t.Fatalf("create counter: %d %s", c, cb)
			}
			var cr struct{ Data counter.Counter }
			_ = json.Unmarshal(cb, &cr)

			c, sb := doReq("PUT", "/api/v1/admin/counters/"+cr.Data.ID+"/services?branch_id="+ygnID, superToken, map[string]any{
				"service_ids": []string{svcA},
			})
			if c != 200 {
				t.Fatalf("set services: %d %s", c, sb)
			}
			c, ob := doReq("PUT", "/api/v1/admin/counters/"+cr.Data.ID+"/operator?branch_id="+ygnID, superToken, map[string]any{
				"user_id": ur.Data.ID,
			})
			if c != 200 {
				t.Fatalf("set operator: %d %s", c, ob)
			}
			_, tok, err := authSvc.Login(ctx, uname, password)
			if err != nil {
				t.Fatal(err)
			}
			opTokens[i] = tok
			c, openB := doReq("POST", "/api/v1/counter/open", tok, nil)
			if c != 200 {
				t.Fatalf("open counter: %d %s", c, openB)
			}
		}

		// 10 counters call simultaneously.
		var wg sync.WaitGroup
		claimed := make(chan string, 10)
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(tok string) {
				defer wg.Done()
				c, b := doReq("POST", "/api/v1/counter/call-next", tok, nil)
				if c != 200 {
					t.Errorf("call-next failed: %d %s", c, b)
					return
				}
				var r struct{ Data queueapp.CallNextResult }
				_ = json.Unmarshal(b, &r)
				if r.Data.Ticket == nil {
					t.Errorf("expected ticket, got empty")
					return
				}
				claimed <- r.Data.Ticket.ID
			}(opTokens[i])
		}
		wg.Wait()
		close(claimed)
		uniq := make(map[string]struct{})
		for id := range claimed {
			uniq[id] = struct{}{}
		}
		if len(uniq) != 10 {
			t.Fatalf("expected 10 distinct tickets, got %d", len(uniq))
		}

		// Complete counter 0's ticket, then fire 20 simultaneous Call Next on counter 0.
		c0, b0 := doReq("GET", "/api/v1/counter/current-ticket", opTokens[0], nil)
		if c0 != 200 {
			t.Fatalf("current-ticket: %d %s", c0, b0)
		}
		var cur struct {
			Data struct{ Ticket *domain.Ticket }
		}
		_ = json.Unmarshal(b0, &cur)
		c0, b0 = doReq("POST", "/api/v1/counter/tickets/"+cur.Data.Ticket.ID+"/start", opTokens[0], nil)
		if c0 != 200 {
			t.Fatalf("start service: %d %s", c0, b0)
		}
		c0, b0 = doReq("GET", "/api/v1/display/state", tvToken, nil)
		var loadedDisplay struct{ Data queueapp.DisplayState }
		if err := json.Unmarshal(b0, &loadedDisplay); c0 != 200 || err != nil {
			t.Fatalf("display state under concurrent calls: %d %s (%v)", c0, b0, err)
		}
		active := make(map[string]domain.TicketStatus)
		for _, ticket := range loadedDisplay.Data.ActiveCalls {
			active[ticket.ID] = ticket.Status
		}
		for id := range uniq {
			want := domain.StatusCalled
			if id == cur.Data.Ticket.ID {
				want = domain.StatusServing
			}
			if active[id] != want {
				t.Errorf("display status for %s: got %q, want %q", id, active[id], want)
			}
		}
		doReq("POST", "/api/v1/counter/tickets/"+cur.Data.Ticket.ID+"/complete", opTokens[0], nil)

		var okCnt, busyCnt atomic.Int32
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, _ := doReq("POST", "/api/v1/counter/call-next", opTokens[0], nil)
				switch c {
				case 200:
					okCnt.Add(1)
				case 409:
					busyCnt.Add(1)
				default:
					t.Errorf("unexpected status %d", c)
				}
			}()
		}
		wg.Wait()
		if okCnt.Load() != 1 || busyCnt.Load() != 19 {
			t.Fatalf("same counter concurrency: ok=%d, busy=%d, want 1 and 19", okCnt.Load(), busyCnt.Load())
		}

		// Cross-branch denial: Mandalay operator cannot access Yangon tickets.
		c, mdyOpB := doReq("POST", "/api/v1/admin/users", superToken, map[string]any{
			"username": "mdyop", "display_name": "MDY Op", "password": password, "role": identity.Operator, "branch_id": mdyID,
		})
		if c != 201 {
			t.Fatalf("create mdy op: %d %s", c, mdyOpB)
		}
		_, mdyTok, _ := authSvc.Login(ctx, "mdyop", password)
		c, _ = doReq("POST", "/api/v1/admin/tickets/"+cur.Data.Ticket.ID+"/cancel", mdyTok, nil)
		if c != 404 {
			t.Fatalf("cross-branch cancel should not expose ticket (got %d, want 404)", c)
		}

		// WebSocket live notification on TV connection.
		c, wsTicketBody := doReq("POST", "/api/v1/realtime/ticket", tvToken, nil)
		if c != 200 {
			t.Fatalf("realtime ticket: %d %s", c, wsTicketBody)
		}
		var wsTicketResp struct {
			Data struct{ Ticket string }
		}
		_ = json.Unmarshal(wsTicketBody, &wsTicketResp)
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws?ticket=" + wsTicketResp.Data.Ticket
		wsConn, _, err := websocket.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("ws dial: %v", err)
		}
		defer wsConn.CloseNow()

		// Recall counter 1's active ticket and verify TV receives queue.ticket.recalled.
		_, b1 := doReq("GET", "/api/v1/counter/current-ticket", opTokens[1], nil)
		var cur1 struct {
			Data struct{ Ticket *domain.Ticket }
		}
		_ = json.Unmarshal(b1, &cur1)
		c, _ = doReq("POST", "/api/v1/counter/tickets/"+cur1.Data.Ticket.ID+"/recall", opTokens[1], nil)
		if c != 200 {
			t.Fatalf("recall failed: %d", c)
		}
		_, rawWS, err := wsConn.Read(ctx)
		if err != nil {
			t.Fatalf("ws read: %v", err)
		}
		var wsMsg realtime.Message
		_ = json.Unmarshal(rawWS, &wsMsg)
		if wsMsg.Type != "queue.ticket.recalled" || wsMsg.BranchID != ygnID {
			t.Fatalf("unexpected ws notification: %+v", wsMsg)
		}
		var live queueapp.NotificationData
		if err := json.Unmarshal(wsMsg.Data, &live); err != nil {
			t.Fatal(err)
		}
		if wsMsg.BranchRevision < 1 || live.TicketID != cur1.Data.Ticket.ID ||
			live.TicketNumber != cur1.Data.Ticket.TicketNumber || live.CounterCode == "" ||
			live.Status != domain.StatusCalled || live.BusinessDate != cur1.Data.Ticket.BusinessDate {
			t.Fatalf("incomplete live display event: revision %d, data %+v", wsMsg.BranchRevision, live)
		}
		c, displayBody := doReq("GET", "/api/v1/display/state", tvToken, nil)
		var snapshot struct{ Data queueapp.DisplayState }
		if err := json.Unmarshal(displayBody, &snapshot); c != 200 || err != nil {
			t.Fatalf("display snapshot: %d %s (%v)", c, displayBody, err)
		}
		if snapshot.Data.BranchRevision != wsMsg.BranchRevision {
			t.Fatalf("snapshot revision %d does not match committed event revision %d", snapshot.Data.BranchRevision, wsMsg.BranchRevision)
		}

		// Daily reset across branch-local midnight (Yangon 2026-12-04 00:05).
		clk.Set(time.Date(2026, 12, 3, 17, 35, 0, 0, time.UTC))
		c, nextDayBody := doReq("POST", "/api/v1/kiosk/tickets", kioskToken, map[string]any{
			"service_id": svcA, "request_id": uuid.NewString(),
		})
		if c != 201 {
			t.Fatalf("midnight ticket failed: %d %s", c, nextDayBody)
		}
		var nextDayResp struct{ Data domain.Ticket }
		_ = json.Unmarshal(nextDayBody, &nextDayResp)
		if nextDayResp.Data.TicketNumber != "A-0001" || nextDayResp.Data.BusinessDate != "2026-12-04" {
			t.Fatalf("expected reset A-0001 on 2026-12-04, got %s on %s", nextDayResp.Data.TicketNumber, nextDayResp.Data.BusinessDate)
		}

		// Dashboard & Summary reports.
		c, dashB := doReq("GET", "/api/v1/admin/dashboard?branch_id="+ygnID, superToken, nil)
		if c != 200 {
			t.Fatalf("dashboard: %d %s", c, dashB)
		}
		var dash struct{ Data report.Dashboard }
		_ = json.Unmarshal(dashB, &dash)
		if dash.Data.UnresolvedPreviousDays == 0 {
			t.Fatal("expected unresolved previous day tickets on dashboard")
		}
		c, sumB := doReq("GET", "/api/v1/admin/reports/summary?branch_id="+ygnID+"&from=2026-12-03&to=2026-12-04", superToken, nil)
		if c != 200 {
			t.Fatalf("summary report: %d %s", c, sumB)
		}

		// Transaction rollback: if event insertion fails inside a transaction, ticket state remains unchanged.
		err = database.WithTransaction(ctx, db, logger, pgx.TxOptions{}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE queue_tickets SET status = 'CANCELLED' WHERE id = $1", cur1.Data.Ticket.ID); err != nil {
				return err
			}
			// Violate queue_events CHECK (user_id IS NULL OR device_id IS NULL).
			_, err := tx.Exec(ctx, `INSERT INTO queue_events(branch_id,ticket_id,user_id,device_id,request_id,event_type)
				VALUES($1,$2,$3,'dev-1',gen_random_uuid(),'CANCELLED')`, ygnID, cur1.Data.Ticket.ID, superID)
			return err
		})
		if err == nil {
			t.Fatal("expected check constraint error to abort transaction")
		}
		var statusAfter string
		if err := db.QueryRow(ctx, "SELECT status::text FROM queue_tickets WHERE id = $1", cur1.Data.Ticket.ID).Scan(&statusAfter); err != nil {
			t.Fatal(err)
		}
		if statusAfter != string(domain.StatusCalled) {
			t.Fatalf("ticket status mutated despite rollback: got %s, want CALLED", statusAfter)
		}
	})
}

func TestServiceSequenceResetBeforeLimit(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	branchID := uuid.NewString()
	serviceID := uuid.NewString()
	now := time.Date(2026, 12, 4, 5, 0, 0, 0, time.UTC)

	if _, err := db.Exec(ctx, "INSERT INTO branches(id,code,name,timezone) VALUES($1,'RST','Reset','Asia/Yangon')", branchID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO services(id,branch_id,name,prefix,last_number,last_sequence_date)
		VALUES($1,$2,'Reset Service','R',42,'2026-12-03')`, serviceID, branchID); err != nil {
		t.Fatal(err)
	}

	app := queueapp.Service{
		Repo:   queuepostgres.Repository{DB: db, Logger: logger},
		Logger: logger,
		Now:    func() time.Time { return now },
	}
	admin := identity.Principal{ActorType: "USER", Role: identity.Admin, BranchID: branchID, Subject: uuid.NewString()}

	batch, err := app.ResetServiceSequence(ctx, admin, "", serviceID)
	if err != nil {
		t.Fatal(err)
	}
	if batch != 2 {
		t.Fatalf("sequence batch = %d, want 2", batch)
	}

	var lastNumber int
	var storedBatch int
	var date string
	if err := db.QueryRow(ctx, `SELECT last_number, sequence_batch, last_sequence_date::text FROM services WHERE id = $1`, serviceID).
		Scan(&lastNumber, &storedBatch, &date); err != nil {
		t.Fatal(err)
	}
	if lastNumber != 0 || storedBatch != 2 || date != "2026-12-04" {
		t.Fatalf("service sequence = %d, batch = %d, date = %s", lastNumber, storedBatch, date)
	}
}
