package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"qpass/internal/modules/auth"
	queue "qpass/internal/modules/queue/application"
	queuehttp "qpass/internal/modules/queue/http"
	pg "qpass/internal/modules/queue/postgres"
	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/security"
	"qpass/internal/platform/validation"
	"qpass/internal/shared/identity"
	"slices"
	"testing"
	"time"
)

// Exercise the same service as GET /display/state including branch/timezone resolution.
func displayFixture(t testing.TB) (*pgxpool.Pool, queue.Service, identity.Principal) {
	return displayFixtureSize(t, 100, 1000)
}

func displayFixtureSize(t testing.TB, active, waiting int) (*pgxpool.Pool, queue.Service, identity.Principal) {
	db, dispose := setupTestDB(t)
	t.Cleanup(dispose)
	actor, service := fixture(t, db)
	ctx := t.Context()
	now := time.Date(2026, 12, 18, 4, 0, 0, 0, time.UTC)
	svc := queue.Service{Repo: pg.Repository{DB: db, Logger: slog.Default()}, Now: func() time.Time { return now }}
	insert := func(q string, args ...any) {
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	insert(`INSERT INTO users(id,branch_id,username,display_name,password_hash,role)
 SELECT gen_random_uuid(),$1,'op'||n,'Operator','unused','OPERATOR' FROM generate_series(1,$2::int)n`, actor.BranchID, active)
	insert(`INSERT INTO counters(branch_id,user_id,code,name,status)
 SELECT $1,id,upper(username),'Desk','OPEN' FROM users`, actor.BranchID)
	insert(`INSERT INTO queue_tickets(branch_id,original_service_id,service_id,request_id,creator_type,creator_subject,ticket_number,sequence_number,business_date,status,called_at,counter_id,served_by,started_at)
 SELECT $1,$2,$2,gen_random_uuid(),'DEVICE','test','A-'||n,n,'2026-12-18',
 (CASE WHEN n<=$3::int/2 THEN 'CALLED' WHEN n<=$3 THEN 'SERVING' WHEN n<=$3::int+$4::int THEN 'WAITING' ELSE 'COMPLETED' END)::ticket_status,
 CASE WHEN n<=$3 OR n>$3::int+$4::int THEN now() END,c.id,c.user_id,CASE WHEN n>$3::int/2 AND n<=$3 THEN now() END
 FROM generate_series(1,10000)n LEFT JOIN (SELECT row_number() OVER() i,id,user_id FROM counters)c ON c.i=n`, actor.BranchID, service, active, waiting)
	insert("ANALYZE queue_tickets")
	return db, svc, actor
}

func TestDisplaySnapshotLoad(t *testing.T) {
	db, svc, actor := displayFixture(t)
	ctx := t.Context()
	if os.Getenv("QPASS_LOAD") == "1" {
		rows, err := db.Query(ctx, `EXPLAIN (ANALYZE, BUFFERS) SELECT id FROM queue_tickets WHERE branch_id=$1 AND business_date='2026-12-18' AND called_at IS NOT NULL ORDER BY called_at DESC,id LIMIT 10`, actor.BranchID)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var plan string
			if err := rows.Scan(&plan); err != nil {
				t.Fatal(err)
			}
			t.Log(plan)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	var samples []time.Duration
	for i := 0; i < 21; i++ {
		start := time.Now()
		state, err := svc.DisplayState(ctx, actor, "")
		if err != nil {
			t.Fatal(err)
		}
		if i != 0 {
			samples = append(samples, time.Since(start))
		}
		calling, serving := 0, 0
		for _, ticket := range state.ActiveCalls {
			switch ticket.Status {
			case "CALLED":
				calling++
			case "SERVING":
				serving++
			}
		}
		if calling != 50 || serving != 50 || state.TotalWaiting != 1000 || len(state.WaitingTickets) != 200 || len(state.RecentCalls) != 10 {
			t.Fatalf("incomplete snapshot %d %d %d", calling, serving, state.TotalWaiting)
		}
	}
	slices.Sort(samples)
	t.Log("snapshot service p50", samples[9], "p95", samples[18])
}

func TestSpecializedDisplaySnapshots(t *testing.T) {
	db, svc, actor := displayFixtureSize(t, 500, 5000)
	rows, err := db.Query(t.Context(), "SELECT id::text, status::text FROM queue_tickets WHERE branch_id=$1 AND business_date='2026-12-18' AND status IN ('CALLED','SERVING')", actor.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	expected := make(map[string]string)
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		expected[id] = status
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	queuehttp.NewHandler(svc, validation.New(), slog.Default(), httpapi.NewRateLimiter(1000, time.Minute), 1<<20).Register(mux, func(permission string, handler http.HandlerFunc) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if permission != "display.read" {
				t.Fatalf("unexpected permission %s", permission)
			}
			handler(w, r.WithContext(identity.WithPrincipal(r.Context(), actor)))
		})
	})
	get := func(path string, data any) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/display/"+path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned %d", path, rec.Code)
		}
		var envelope struct{ Data json.RawMessage }
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(envelope.Data, data); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s response bytes %d", path, rec.Body.Len())
	}
	var active struct {
		Tickets []struct{ ID, Status string } `json:"active_calls"`
		Calling int                           `json:"total_calling"`
		Serving int                           `json:"total_serving"`
		Total   int                           `json:"total_active"`
	}
	get("active", &active)
	if active.Calling != 250 || active.Serving != 250 || active.Total != 500 || len(active.Tickets) != len(expected) {
		t.Fatalf("unexpected active totals or length")
	}
	for _, ticket := range active.Tickets {
		if expected[ticket.ID] != ticket.Status {
			t.Fatalf("unexpected or duplicated ticket %s", ticket.ID)
		}
		delete(expected, ticket.ID)
	}
	if len(expected) != 0 {
		t.Fatalf("%d database tickets omitted", len(expected))
	}
	var waiting struct {
		Tickets []json.RawMessage `json:"waiting_tickets"`
		Total   int               `json:"total_waiting"`
	}
	get("waiting?waiting_limit=10", &waiting)
	if len(waiting.Tickets) != 10 || waiting.Total != 5000 {
		t.Fatalf("unexpected waiting snapshot size or total")
	}
}

func BenchmarkDisplayHTTP(b *testing.B) {
	db, svc, actor := displayFixture(b)
	ctx := b.Context()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	passwords := security.NewPasswords(19456, 2, 1, 4)
	const password = "fixture-display-only"
	hash, err := passwords.Hash(ctx, password)
	if err != nil {
		b.Fatal(err)
	}
	// Exercise several authorized devices without disabling the per-actor limiter.
	var displays []auth.Device
	for i := range 5 {
		displays = append(displays, auth.Device{ID: fmt.Sprintf("tv-ygn-%d", i), Type: identity.TV, Branch: actor.BranchID, Hash: hash, Active: true})
	}
	devices, err := json.Marshal(map[string]any{"devices": displays})
	if err != nil {
		b.Fatal(err)
	}
	file := filepath.Join(b.TempDir(), "devices.json")
	if err := os.WriteFile(file, devices, 0600); err != nil {
		b.Fatal(err)
	}
	tokens := security.Tokens{Key: bytes.Repeat([]byte{7}, 32), Issuer: "qms-test", Audience: "qms-api", Now: time.Now}
	authentication, err := auth.New(ctx, auth.Postgres{DB: db}, passwords, tokens, file, 15*time.Minute, time.Hour, 24*time.Hour)
	if err != nil {
		b.Fatal(err)
	}
	var sessions []string
	for _, tv := range displays {
		_, token, err := authentication.DeviceLogin(ctx, tv.ID, password)
		if err != nil {
			b.Fatal(err)
		}
		sessions = append(sessions, token)
	}
	mux := http.NewServeMux()
	guard := auth.Register(mux, authentication, logger, 5*time.Second, 1<<20, true)
	queuehttp.NewHandler(svc, validation.New(), logger, httpapi.NewRateLimiter(1000, time.Minute), 1<<20).Register(mux, guard.Require)
	handler := httpapi.Middleware(mux, logger)
	run := func(i int) int {
		token := sessions[i%len(sessions)]
		req := httptest.NewRequest("GET", "/api/v1/display/state", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatal(rec.Code)
		}
		return rec.Body.Len()
	}
	size := run(0)
	samples := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		start := time.Now()
		run(i)
		samples[i] = time.Since(start)
	}
	b.StopTimer()
	slices.Sort(samples)
	b.ReportMetric(float64(size), "bytes/response")
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "req/s")
	for _, n := range []int{50, 95, 99} {
		b.ReportMetric(float64(samples[(n*b.N-1)/100].Microseconds())/1000, fmt.Sprintf("p%d-ms", n))
	}
}
