package messaging

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"
	"qpass/internal/platform/outbox"
	"qpass/internal/platform/realtime"
	"time"
)

func (s *Service) receive(ctx context.Context, msg jetstream.Msg) {
	meta, err := msg.Metadata()
	if err == nil && meta.NumDelivered > 1 {
		s.redelivered.Add(1)
	}
	var e outbox.Event
	if json.Unmarshal(msg.Data(), &e) != nil || e.Schema != 1 || uuid.Validate(e.EventID) != nil || uuid.Validate(e.BranchID) != nil || e.Subject() != msg.Subject() || msg.Headers().Get("Nats-Msg-Id") != e.EventID {
		s.rejected.Add(1)
		s.log.Warn("messaging.invalid")
		_ = msg.Term()
		return
	}
	// Compare with the exact immutable source, including audience, revision and route.
	check, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var match, fresh bool
	err = s.db.QueryRow(check, `SELECT EXISTS(SELECT FROM realtime_outbox WHERE event_id=$1 AND subject=$2 AND payload=$3::jsonb),
 $4::timestamptz BETWEEN greatest($5::timestamptz,clock_timestamp()-interval '10 seconds') AND clock_timestamp()+interval '1 second'
 AND ($6::text NOT IN ('queue.ticket.called','queue.ticket.recalled') OR EXISTS(
 SELECT FROM queue_events ev JOIN queue_tickets qt ON qt.id=ev.ticket_id WHERE ev.id=$1 AND qt.status='CALLED'
 AND qt.counter_id=ev.counter_id))`, e.EventID, msg.Subject(), msg.Data(), e.OccurredAt, s.boundary, e.Type).Scan(&match, &fresh)
	if err != nil {
		s.dbErrors.Add(1)
		if meta != nil && meta.NumDelivered >= 5 {
			s.rejected.Add(1)
			s.log.Error("messaging.validation_exhausted", "event_id", e.EventID)
		}
		_ = msg.NakWithDelay(time.Second)
		return
	}
	if !match {
		s.rejected.Add(1)
		s.log.Warn("messaging.mismatch", "event_id", e.EventID)
		_ = msg.Term()
		return
	}
	s.received.Add(1)
	s.delay.Store(time.Since(e.OccurredAt).Milliseconds())
	if s.cfg.Mode == "shadow" {
		if e.CounterStatus == "" && e.Route.Mode == "shadow" {
			s.shadow.Add(1)
		}
	} else if e.Route.Mode != "jetstream" || e.Route.Epoch != s.cfg.Epoch || !fresh {
		s.stale.Add(1)
	} else if e.CounterStatus == "" {
		// A single serial consumer per hub. Ticket publication follows branch revision order.
		last := s.revisions[e.BranchID]
		if e.BranchRevision <= last {
			s.duplicates.Add(1)
		} else {
			if last > 0 && e.BranchRevision > last+1 {
				s.log.Warn("messaging.gap", "branch_id", e.BranchID, "revision", e.BranchRevision)
			}
			if err := (realtime.Publisher{Hub: s.hub}).Publish(ctx, e.QueueNotification); err != nil {
				s.rejected.Add(1)
				_ = msg.Term()
				return
			}
			s.revisions[e.BranchID] = e.BranchRevision
			s.broadcast.Add(1)
		}
	}
	_ = msg.Ack()
}
