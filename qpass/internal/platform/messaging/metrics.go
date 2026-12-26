package messaging

import (
	"context"
	"fmt"
	"net/http"
	"qpass/internal/platform/database"
	"qpass/internal/platform/httpapi"
	"time"
)

func (s *Service) backlog(ctx context.Context) (int64, int64, float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var waiting, failed int64
	var age float64
	err := s.db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status!='FAILED'),count(*) FILTER(WHERE status='FAILED'),
 COALESCE(extract(epoch FROM clock_timestamp()-min(created_at)),0)::float8 FROM realtime_outbox WHERE status!='PUBLISHED'`).Scan(&waiting, &failed, &age)
	return waiting, failed, age, err
}

func (s *Service) Health(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Mode != "local" {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		var blocked bool
		err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM realtime_outbox WHERE status!='PUBLISHED' AND created_at<now()-interval '10 seconds')
 OR EXISTS (SELECT FROM realtime_outbox WHERE status='FAILED')`).Scan(&blocked)
		if err != nil || !s.connected.Load() || !s.ready.Load() || blocked || s.lag.Load() > 128 {
			http.Error(w, "DEGRADED", 503)
			return
		}
	}
	fmt.Fprintln(w, "UP")
}
func (s *Service) Metrics(w http.ResponseWriter, r *http.Request) {
	waiting, failed, age, err := s.backlog(r.Context())
	if err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	up := 0
	if s.connected.Load() && s.ready.Load() {
		up = 1
	}
	pool := s.db.Stat()
	for k, v := range map[string]any{
		"local_overflow_total": s.overflow.Load(),
		"pool_in_use":          pool.AcquiredConns(), "pool_capacity": pool.MaxConns(), "pool_wait_total": pool.EmptyAcquireCount(),
		"pool_cancelled_total": pool.CanceledAcquireCount(), "pool_acquire_seconds_sum": pool.AcquireDuration().Seconds(),
		"outbox_pending": waiting, "outbox_failed": failed, "outbox_oldest_seconds": age,
		"publish_seconds_sum": float64(s.publishTime.Load()) / 1e9,
		"messaging_up":        up, "publish_confirmed_total": s.published.Load(), "publish_errors_total": s.failures.Load(),
		"messaging_db_errors_total": s.dbErrors.Load(), "consumer_received_total": s.received.Load(),
		"consumer_lag": s.lag.Load(), "redelivered_total": s.redelivered.Load(), "rejected_total": s.rejected.Load(),
		"duplicates_total": s.duplicates.Load(), "shadow_matched_total": s.shadow.Load(), "fenced_total": s.stale.Load(),
		"local_broadcast_total": s.local.Load(),
		"broadcast_total":       s.broadcast.Load(), "last_event_delay_ms": s.delay.Load(),
		"ws_active": s.hub.Active(), "ws_slow_total": s.hub.Dropped.Load(),
		"db_deadlocks_total":   database.Deadlocks.Load(),
		"db_transaction_count": database.Transactions.Load(), "db_transaction_seconds_sum": float64(database.Elapsed.Load()) / 1e9,
	} {
		fmt.Fprintf(w, "qpass_%s %v\n", k, v)
	}
	httpapi.WriteMetrics(w)
}
