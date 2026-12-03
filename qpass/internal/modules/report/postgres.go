package report

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/platform/database"
	"qpass/internal/shared/apperror"
)

type Postgres struct {
	DB     *pgxpool.Pool
	Logger *slog.Logger
}

func (p Postgres) BranchMeta(ctx context.Context, branchID string) (BranchMeta, error) {
	var b BranchMeta
	err := p.DB.QueryRow(ctx, "SELECT id::text, timezone FROM branches WHERE id = $1", branchID).Scan(&b.ID, &b.Timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, apperror.NotFound("Branch not found.")
	}
	return b, err
}

func (p Postgres) Dashboard(ctx context.Context, branchID, timezone, businessDate string) (Dashboard, error) {
	d := Dashboard{
		BranchID:     branchID,
		BusinessDate: businessDate,
		Timezone:     timezone,
		Services:     make([]DashboardServiceItem, 0),
	}
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE status = 'WAITING')::int,
				COUNT(*) FILTER (WHERE status = 'CALLED')::int,
				COUNT(*) FILTER (WHERE status = 'SERVING')::int,
				COUNT(*) FILTER (WHERE status = 'COMPLETED')::int,
				COUNT(*) FILTER (WHERE status = 'SKIPPED')::int,
				COUNT(*) FILTER (WHERE status = 'CANCELLED')::int
			FROM queue_tickets
			WHERE branch_id = $1 AND business_date = $2::date`, branchID, businessDate).
			Scan(&d.Tickets.Total, &d.Tickets.Waiting, &d.Tickets.Called, &d.Tickets.Serving,
				&d.Tickets.Completed, &d.Tickets.Skipped, &d.Tickets.Cancelled); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)::int
			FROM queue_tickets
			WHERE branch_id = $1
				AND business_date < $2::date
				AND status IN ('WAITING', 'CALLED', 'SERVING', 'SKIPPED')`, branchID, businessDate).
			Scan(&d.UnresolvedPreviousDays); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			SELECT
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE is_active)::int,
				COUNT(*) FILTER (WHERE status = 'OPEN')::int,
				COUNT(*) FILTER (WHERE status = 'PAUSED')::int,
				COUNT(*) FILTER (WHERE status = 'CLOSED')::int
			FROM counters
			WHERE branch_id = $1`, branchID).
			Scan(&d.Counters.Total, &d.Counters.Active, &d.Counters.Open, &d.Counters.Paused, &d.Counters.Closed); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT s.id::text, s.name, s.prefix,
				COUNT(qt.id) FILTER (WHERE qt.status = 'WAITING')::int,
				COUNT(qt.id) FILTER (WHERE qt.status IN ('CALLED', 'SERVING'))::int,
				COUNT(qt.id) FILTER (WHERE qt.status = 'COMPLETED')::int
			FROM services s
			LEFT JOIN queue_tickets qt
				ON qt.branch_id = s.branch_id
				AND qt.service_id = s.id
				AND qt.business_date = $2::date
			WHERE s.branch_id = $1 AND s.is_active = true
			GROUP BY s.id, s.name, s.prefix, s.display_order
			ORDER BY s.display_order ASC, s.name ASC, s.id ASC`, branchID, businessDate)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item DashboardServiceItem
			if err := rows.Scan(&item.ServiceID, &item.Name, &item.Prefix, &item.WaitingCount, &item.ServingCount, &item.CompletedCount); err != nil {
				return err
			}
			d.Services = append(d.Services, item)
		}
		return rows.Err()
	})
	return d, err
}

func (p Postgres) Summary(ctx context.Context, branchID, timezone, fromDate, toDate string) (SummaryReport, error) {
	r := SummaryReport{
		BranchID:  branchID,
		Timezone:  timezone,
		FromDate:  fromDate,
		ToDate:    toDate,
		Services:  make([]ServiceReport, 0),
		Counters:  make([]CounterReport, 0),
		PeakHours: make([]PeakHour, 0),
	}
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE status = 'WAITING')::int,
				COUNT(*) FILTER (WHERE status = 'CALLED')::int,
				COUNT(*) FILTER (WHERE status = 'SERVING')::int,
				COUNT(*) FILTER (WHERE status = 'COMPLETED')::int,
				COUNT(*) FILTER (WHERE status = 'SKIPPED')::int,
				COUNT(*) FILTER (WHERE status = 'CANCELLED')::int
			FROM queue_tickets
			WHERE branch_id = $1 AND business_date BETWEEN $2::date AND $3::date`, branchID, fromDate, toDate).
			Scan(&r.Tickets.Total, &r.Tickets.Waiting, &r.Tickets.Called, &r.Tickets.Serving,
				&r.Tickets.Completed, &r.Tickets.Skipped, &r.Tickets.Cancelled); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			WITH wait_events AS (
				SELECT
					qe.ticket_id,
					qe.event_type,
					qe.created_at,
					LAG(qe.event_type) OVER (PARTITION BY qe.ticket_id ORDER BY qe.created_at, qe.id) AS prev_type,
					LAG(qe.created_at) OVER (PARTITION BY qe.ticket_id ORDER BY qe.created_at, qe.id) AS prev_at
				FROM queue_events qe
				JOIN queue_tickets qt ON qt.branch_id = qe.branch_id AND qt.id = qe.ticket_id
				WHERE qe.branch_id = $1
					AND qt.business_date BETWEEN $2::date AND $3::date
					AND qe.event_type IN ('CREATED', 'REQUEUED', 'TRANSFERRED', 'CALLED')
			),
			service_events AS (
				SELECT
					qe.ticket_id,
					qe.event_type,
					qe.created_at,
					LAG(qe.event_type) OVER (PARTITION BY qe.ticket_id ORDER BY qe.created_at, qe.id) AS prev_type,
					LAG(qe.created_at) OVER (PARTITION BY qe.ticket_id ORDER BY qe.created_at, qe.id) AS prev_at
				FROM queue_events qe
				JOIN queue_tickets qt ON qt.branch_id = qe.branch_id AND qt.id = qe.ticket_id
				WHERE qe.branch_id = $1
					AND qt.business_date BETWEEN $2::date AND $3::date
					AND qe.event_type IN ('STARTED', 'COMPLETED', 'TRANSFERRED', 'CANCELLED')
			)
			SELECT
				COALESCE((SELECT AVG(EXTRACT(EPOCH FROM (created_at - prev_at))) FROM wait_events WHERE event_type = 'CALLED' AND prev_type IN ('CREATED', 'REQUEUED', 'TRANSFERRED')), 0)::float8,
				COALESCE((SELECT AVG(EXTRACT(EPOCH FROM (created_at - prev_at))) FROM service_events WHERE event_type IN ('COMPLETED', 'TRANSFERRED', 'CANCELLED') AND prev_type = 'STARTED'), 0)::float8`,
			branchID, fromDate, toDate).Scan(&r.AvgWaitSeconds, &r.AvgServiceSeconds); err != nil {
			return err
		}

		svcRows, err := tx.Query(ctx, `
			WITH wait_intervals AS (
				SELECT
					qt.service_id,
					EXTRACT(EPOCH FROM (qe.created_at - prev.prev_at)) AS sec
				FROM (
					SELECT
						ticket_id, branch_id, event_type, created_at,
						LAG(event_type) OVER (PARTITION BY ticket_id ORDER BY created_at, id) AS prev_type,
						LAG(created_at) OVER (PARTITION BY ticket_id ORDER BY created_at, id) AS prev_at
					FROM queue_events
					WHERE branch_id = $1 AND event_type IN ('CREATED', 'REQUEUED', 'TRANSFERRED', 'CALLED')
				) qe
				JOIN (SELECT 1) prev_dummy ON true
				JOIN queue_tickets qt ON qt.branch_id = qe.branch_id AND qt.id = qe.ticket_id
				CROSS JOIN LATERAL (SELECT qe.prev_at) prev
				WHERE qt.business_date BETWEEN $2::date AND $3::date
					AND qe.event_type = 'CALLED'
					AND qe.prev_type IN ('CREATED', 'REQUEUED', 'TRANSFERRED')
			),
			svc_intervals AS (
				SELECT
					qt.service_id,
					EXTRACT(EPOCH FROM (qe.created_at - qe.prev_at)) AS sec
				FROM (
					SELECT
						ticket_id, branch_id, event_type, created_at,
						LAG(event_type) OVER (PARTITION BY ticket_id ORDER BY created_at, id) AS prev_type,
						LAG(created_at) OVER (PARTITION BY ticket_id ORDER BY created_at, id) AS prev_at
					FROM queue_events
					WHERE branch_id = $1 AND event_type IN ('STARTED', 'COMPLETED', 'TRANSFERRED', 'CANCELLED')
				) qe
				JOIN queue_tickets qt ON qt.branch_id = qe.branch_id AND qt.id = qe.ticket_id
				WHERE qt.business_date BETWEEN $2::date AND $3::date
					AND qe.event_type IN ('COMPLETED', 'TRANSFERRED', 'CANCELLED')
					AND qe.prev_type = 'STARTED'
			)
			SELECT
				s.id::text, s.name, s.prefix,
				COUNT(qt.id)::int,
				COUNT(qt.id) FILTER (WHERE qt.status = 'COMPLETED')::int,
				COUNT(qt.id) FILTER (WHERE qt.status = 'SKIPPED')::int,
				COUNT(qt.id) FILTER (WHERE qt.status = 'CANCELLED')::int,
				COALESCE((SELECT AVG(w.sec) FROM wait_intervals w WHERE w.service_id = s.id), 0)::float8,
				COALESCE((SELECT AVG(si.sec) FROM svc_intervals si WHERE si.service_id = s.id), 0)::float8
			FROM services s
			LEFT JOIN queue_tickets qt
				ON qt.branch_id = s.branch_id
				AND qt.service_id = s.id
				AND qt.business_date BETWEEN $2::date AND $3::date
			WHERE s.branch_id = $1
			GROUP BY s.id, s.name, s.prefix, s.display_order
			ORDER BY s.display_order ASC, s.name ASC, s.id ASC`, branchID, fromDate, toDate)
		if err != nil {
			return err
		}
		for svcRows.Next() {
			var sr ServiceReport
			if err := svcRows.Scan(&sr.ServiceID, &sr.ServiceName, &sr.Prefix, &sr.TotalTickets,
				&sr.CompletedTickets, &sr.SkippedTickets, &sr.CancelledTickets,
				&sr.AvgWaitSeconds, &sr.AvgServiceSeconds); err != nil {
				svcRows.Close()
				return err
			}
			r.Services = append(r.Services, sr)
		}
		if err := svcRows.Err(); err != nil {
			svcRows.Close()
			return err
		}
		svcRows.Close()

		cntRows, err := tx.Query(ctx, `
			WITH svc_intervals AS (
				SELECT
					qe.counter_id,
					EXTRACT(EPOCH FROM (qe.created_at - qe.prev_at)) AS sec
				FROM (
					SELECT
						ticket_id, branch_id, counter_id, event_type, created_at,
						LAG(event_type) OVER (PARTITION BY ticket_id ORDER BY created_at, id) AS prev_type,
						LAG(created_at) OVER (PARTITION BY ticket_id ORDER BY created_at, id) AS prev_at
					FROM queue_events
					WHERE branch_id = $1 AND event_type IN ('STARTED', 'COMPLETED', 'TRANSFERRED', 'CANCELLED')
				) qe
				JOIN queue_tickets qt ON qt.branch_id = qe.branch_id AND qt.id = qe.ticket_id
				WHERE qt.business_date BETWEEN $2::date AND $3::date
					AND qe.event_type IN ('COMPLETED', 'TRANSFERRED', 'CANCELLED')
					AND qe.prev_type = 'STARTED'
			)
			SELECT
				c.id::text, c.code, c.name,
				COUNT(qe.id) FILTER (WHERE qe.event_type = 'CALLED')::int,
				COUNT(qe.id) FILTER (WHERE qe.event_type = 'COMPLETED')::int,
				COUNT(qe.id) FILTER (WHERE qe.event_type = 'SKIPPED')::int,
				COALESCE((SELECT AVG(si.sec) FROM svc_intervals si WHERE si.counter_id = c.id), 0)::float8
			FROM counters c
			LEFT JOIN queue_events qe
				ON qe.branch_id = c.branch_id
				AND qe.counter_id = c.id
				AND EXISTS (
					SELECT 1 FROM queue_tickets qt
					WHERE qt.branch_id = qe.branch_id
						AND qt.id = qe.ticket_id
						AND qt.business_date BETWEEN $2::date AND $3::date
				)
			WHERE c.branch_id = $1
			GROUP BY c.id, c.code, c.name
			ORDER BY c.code ASC, c.id ASC`, branchID, fromDate, toDate)
		if err != nil {
			return err
		}
		for cntRows.Next() {
			var cr CounterReport
			if err := cntRows.Scan(&cr.CounterID, &cr.CounterCode, &cr.CounterName,
				&cr.CalledCount, &cr.CompletedCount, &cr.SkippedCount, &cr.AvgServiceSeconds); err != nil {
				cntRows.Close()
				return err
			}
			r.Counters = append(r.Counters, cr)
		}
		if err := cntRows.Err(); err != nil {
			cntRows.Close()
			return err
		}
		cntRows.Close()

		peakRows, err := tx.Query(ctx, `
			SELECT
				EXTRACT(HOUR FROM (qe.created_at AT TIME ZONE $4))::int AS hr,
				COUNT(*)::int AS cnt
			FROM queue_events qe
			JOIN queue_tickets qt ON qt.branch_id = qe.branch_id AND qt.id = qe.ticket_id
			WHERE qe.branch_id = $1
				AND qe.event_type = 'CREATED'
				AND qt.business_date BETWEEN $2::date AND $3::date
			GROUP BY hr
			ORDER BY hr ASC`, branchID, fromDate, toDate, timezone)
		if err != nil {
			return err
		}
		defer peakRows.Close()
		for peakRows.Next() {
			var ph PeakHour
			if err := peakRows.Scan(&ph.Hour, &ph.TicketCount); err != nil {
				return err
			}
			r.PeakHours = append(r.PeakHours, ph)
		}
		return peakRows.Err()
	})
	return r, err
}
