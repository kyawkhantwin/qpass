package messaging

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go/jetstream"
)

// One lease per worker at a time. The predecessor check also sees locked
// rows, so SKIP LOCKED cannot jump over a pending branch revision.
const claimSQL = `
WITH candidate AS (
 SELECT event_id FROM realtime_outbox o
 WHERE status IN ('PENDING','PROCESSING') AND available_at<=statement_timestamp()
 AND NOT EXISTS(SELECT FROM realtime_outbox prior WHERE prior.branch_id=o.branch_id
 AND prior.status IN ('PENDING','PROCESSING') AND prior.revision<o.revision)
 ORDER BY available_at,event_id LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE realtime_outbox o SET status='PROCESSING',attempts=attempts+1,
 lease=gen_random_uuid(),available_at=clock_timestamp()+$1::interval
FROM candidate WHERE o.event_id=candidate.event_id
RETURNING o.event_id::text,o.lease::text,o.subject,o.payload,o.attempts`

func backoff(attempt int) time.Duration {
	base := time.Second << min(attempt-1, 8)
	return base + rand.N(base)
}
func (s *Service) work(ctx context.Context, js jetstream.JetStream) {
	tick := time.NewTicker(s.cfg.Poll)
	defer tick.Stop()
	for ctx.Err() == nil {
		for i := 0; i < s.cfg.Batch && ctx.Err() == nil && s.connected.Load(); i++ {
			var id, lease, subject string
			var payload []byte
			var attempt int
			claim, release := context.WithTimeout(ctx, 3*time.Second)
			err := s.db.QueryRow(claim, claimSQL, s.cfg.Timeout+15*time.Second).Scan(&id, &lease, &subject, &payload, &attempt)
			release()
			if err != nil {
				if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
					s.log.Error("outbox.claim.failed")
					s.dbErrors.Add(1)
				}
				break
			}
			start := time.Now()
			pub, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.Timeout)
			ack, err := js.Publish(pub, subject, payload, jetstream.WithMsgID(id), jetstream.WithExpectStream(s.cfg.Stream))
			cancel()
			done, finish := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			if err == nil && ack.Stream == s.cfg.Stream {
				s.published.Add(1)
				s.publishTime.Add(time.Since(start).Nanoseconds())
				_, err = s.db.Exec(done, `UPDATE realtime_outbox SET status='PUBLISHED',published_at=clock_timestamp(),lease=NULL,last_error=NULL WHERE event_id=$1 AND lease=$2`, id, lease)
				s.log.Debug("outbox.confirmed", "event_id", id, "subject", subject, "attempt", attempt, "duration", time.Since(start), "duplicate", ack.Duplicate)
			} else {
				s.failures.Add(1)
				status := "PENDING"
				if attempt >= s.cfg.Attempts {
					status = "FAILED"
				}
				s.log.Warn("outbox.unconfirmed", "event_id", id, "subject", subject, "attempt", attempt, "status", status)
				_, err = s.db.Exec(done, `UPDATE realtime_outbox SET status=$3,available_at=clock_timestamp()+$4::interval,lease=NULL,last_error='storage_unconfirmed' WHERE event_id=$1 AND lease=$2`, id, lease, status, backoff(attempt))
			}
			finish()
			if err != nil {
				s.dbErrors.Add(1)
				s.log.Error("outbox.finalize.failed", "event_id", id)
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) cleanup(ctx context.Context) {
	_, err := s.db.Exec(ctx, `DELETE FROM realtime_outbox WHERE event_id IN
 (SELECT event_id FROM realtime_outbox WHERE status='PUBLISHED'
 AND published_at<now()-$1::interval ORDER BY published_at LIMIT 1000 FOR UPDATE SKIP LOCKED)`, s.cfg.Retain)
	if err != nil {
		s.dbErrors.Add(1)
		s.log.Warn("outbox.cleanup.failed")
	}
}
