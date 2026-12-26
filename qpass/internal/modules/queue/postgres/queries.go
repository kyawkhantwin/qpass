package queuepostgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"qpass/internal/modules/queue/application"
	"qpass/internal/modules/queue/domain"
	"qpass/internal/platform/database"
	"qpass/internal/shared/apperror"
)

func (r Repository) GetTicket(ctx context.Context, branchID, ticketID string) (domain.Ticket, error) {
	return scanJoinedTicket(r.DB.QueryRow(ctx, `
		SELECT `+ticketJoinedCols+`
		FROM queue_tickets qt
		JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
		LEFT JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
		WHERE qt.branch_id = $1 AND qt.id = $2`, branchID, ticketID))
}

func (r Repository) BranchInfo(ctx context.Context, branchID string) (application.BranchInfo, error) {
	var b application.BranchInfo
	err := r.DB.QueryRow(ctx, "SELECT id::text, code, name, timezone, is_active FROM branches WHERE id = $1", branchID).
		Scan(&b.ID, &b.Code, &b.Name, &b.Timezone, &b.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, apperror.NotFound("Branch not found.")
	}
	return b, err
}

func (r Repository) CounterCurrentTicket(ctx context.Context, branchID, userID string) (*domain.Ticket, error) {
	ticket, err := scanJoinedTicket(r.DB.QueryRow(ctx, `
		SELECT `+ticketJoinedCols+`
		FROM queue_tickets qt
		JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
		JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
		WHERE qt.branch_id = $1 AND c.user_id = $2 AND qt.status IN ('CALLED', 'SERVING')
		LIMIT 1`, branchID, userID))
	if errors.Is(err, apperror.NotFound("")) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ticket, nil
}

func (r Repository) CounterQueue(ctx context.Context, branchID, userID, businessDate string, status domain.TicketStatus, ticketNumber string, limit, offset int) ([]domain.Ticket, int, error) {
	const ticketNumberFilter = `AND ($5 = '' OR CASE WHEN $4::ticket_status = 'SKIPPED'
		THEN strpos(qt.ticket_number, $5) > 0 ELSE qt.ticket_number = $5 END)`
	var total int
	items := make([]domain.Ticket, 0)
	err := database.WithTransaction(ctx, r.DB, r.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var counterID string
		err := tx.QueryRow(ctx, "SELECT id::text FROM counters WHERE branch_id = $1 AND user_id = $2", branchID, userID).Scan(&counterID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NotFound("No counter assigned to this operator.")
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM queue_tickets qt
			WHERE qt.branch_id = $1 AND qt.business_date = $2::date AND qt.status = $4::ticket_status
				`+ticketNumberFilter+`
				AND EXISTS (
					SELECT 1 FROM counter_services cs
					WHERE cs.branch_id = qt.branch_id AND cs.counter_id = $3 AND cs.service_id = qt.service_id
				)`, branchID, businessDate, counterID, string(status), ticketNumber).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT `+ticketJoinedCols+`
			FROM queue_tickets qt
			JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
			LEFT JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
			WHERE qt.branch_id = $1 AND qt.business_date = $2::date AND qt.status = $4::ticket_status
				`+ticketNumberFilter+`
				AND EXISTS (
					SELECT 1 FROM counter_services cs
					WHERE cs.branch_id = qt.branch_id AND cs.counter_id = $3 AND cs.service_id = qt.service_id
				)
			ORDER BY CASE WHEN $4::ticket_status = 'SKIPPED' THEN qt.updated_at END DESC NULLS LAST,
				qt.priority DESC, qt.queued_at ASC, qt.id ASC
			LIMIT $6 OFFSET $7`, branchID, businessDate, counterID, string(status), ticketNumber, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanJoinedTicket(rows)
			if err != nil {
				return err
			}
			items = append(items, t)
		}
		return rows.Err()
	})
	return items, total, err
}

func (r Repository) ListTickets(ctx context.Context, f application.ListFilter) ([]domain.Ticket, int, error) {
	var total int
	items := make([]domain.Ticket, 0)
	err := database.WithTransaction(ctx, r.DB, r.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		const where = `
			WHERE qt.branch_id = $1
				AND (NULLIF($2, '')::uuid IS NULL OR qt.service_id = NULLIF($2, '')::uuid)
				AND (NULLIF($3, '')::ticket_status IS NULL OR qt.status = NULLIF($3, '')::ticket_status)
				AND (NULLIF($4, '')::date IS NULL OR qt.business_date = NULLIF($4, '')::date)`
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM queue_tickets qt "+where,
			f.BranchID, f.ServiceID, f.Status, f.BusinessDate).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT `+ticketJoinedCols+`
			FROM queue_tickets qt
			JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
			LEFT JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
			`+where+`
			ORDER BY qt.business_date DESC, qt.priority DESC, qt.queued_at ASC, qt.id ASC
			LIMIT $5 OFFSET $6`,
			f.BranchID, f.ServiceID, f.Status, f.BusinessDate, f.Limit, f.Offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanJoinedTicket(rows)
			if err != nil {
				return err
			}
			items = append(items, t)
		}
		return rows.Err()
	})
	return items, total, err
}

func (r Repository) ListTicketEvents(ctx context.Context, branchID, ticketID string, limit, offset int) ([]domain.Event, int, error) {
	var total int
	items := make([]domain.Event, 0)
	err := database.WithTransaction(ctx, r.DB, r.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM queue_tickets WHERE branch_id = $1 AND id = $2)", branchID, ticketID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apperror.NotFound("Ticket not found.")
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM queue_events WHERE branch_id = $1 AND ticket_id = $2", branchID, ticketID).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text, branch_id::text, ticket_id::text, counter_id::text, user_id::text,
				device_id, request_id::text, event_type::text, metadata, created_at
			FROM queue_events
			WHERE branch_id = $1 AND ticket_id = $2
			ORDER BY created_at ASC, id ASC
			LIMIT $3 OFFSET $4`, branchID, ticketID, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev domain.Event
			var evType string
			if err := rows.Scan(
				&ev.ID, &ev.BranchID, &ev.TicketID, &ev.CounterID, &ev.UserID,
				&ev.DeviceID, &ev.RequestID, &evType, &ev.Metadata, &ev.CreatedAt,
			); err != nil {
				return err
			}
			ev.EventType = domain.EventType(evType)
			items = append(items, ev)
		}
		return rows.Err()
	})
	return items, total, err
}

func (r Repository) DisplayState(ctx context.Context, branch application.BranchInfo, businessDate string, waitingLimit int, view application.DisplayView) (application.DisplayState, error) {
	state := application.DisplayState{
		Branch:         branch,
		BusinessDate:   businessDate,
		ActiveCalls:    make([]domain.Ticket, 0),
		RecentCalls:    make([]domain.Ticket, 0),
		WaitingCounts:  make([]application.ServiceWaitingCount, 0),
		WaitingTickets: make([]application.DisplayWaitingTicket, 0),
	}
	err := database.WithTransaction(ctx, r.DB, r.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		// One round trip for the selected reads, all on the same repeatable-read snapshot.
		var batch pgx.Batch
		batch.Queue(`SELECT COALESCE((SELECT revision FROM queue_branch_revisions WHERE branch_id = $1), 0)`, branch.ID)
		if view != application.DisplayWaiting {
			batch.Queue(`
			SELECT `+ticketJoinedCols+`
			FROM queue_tickets qt
			JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
			LEFT JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
			WHERE qt.branch_id = $1 AND qt.business_date = $2::date AND qt.status IN ('CALLED', 'SERVING')
			ORDER BY qt.called_at DESC NULLS LAST, qt.id ASC`, branch.ID, businessDate)
		}
		if view != application.DisplayActive {
			batch.Queue(`
			SELECT qt.ticket_number, s.name, qt.id::text, qt.priority, qt.queued_at
			FROM queue_tickets qt
			JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id AND s.is_active
			WHERE qt.branch_id = $1 AND qt.business_date = $2::date AND qt.status = 'WAITING'
			ORDER BY qt.priority DESC, qt.queued_at, qt.id LIMIT $3`, branch.ID, businessDate, waitingLimit)
		}
		if view == application.DisplayAll {
			batch.Queue(`
			SELECT `+ticketJoinedCols+`
			FROM queue_tickets qt
			JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
			LEFT JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
			WHERE qt.branch_id = $1 AND qt.business_date = $2::date AND qt.called_at IS NOT NULL
			ORDER BY qt.called_at DESC, qt.id ASC
			LIMIT 10`, branch.ID, businessDate)
		}
		if view != application.DisplayActive {
			batch.Queue(`
			SELECT s.id::text, s.name, COALESCE(s.name_mm, ''), s.prefix,
				COUNT(qt.id)::int AS waiting_count
			FROM services s
			LEFT JOIN queue_tickets qt
				ON qt.branch_id = s.branch_id
				AND qt.service_id = s.id
				AND qt.business_date = $2::date
				AND qt.status = 'WAITING'
			WHERE s.branch_id = $1 AND s.is_active = true
			GROUP BY s.id, s.name, s.name_mm, s.prefix, s.display_order
			ORDER BY s.display_order ASC, s.name ASC, s.id ASC`, branch.ID, businessDate)
		}
		results := tx.SendBatch(ctx, &batch)
		defer results.Close()
		if err := results.QueryRow().Scan(&state.BranchRevision); err != nil {
			return err
		}
		if view != application.DisplayWaiting {
			activeRows, err := results.Query()
			if err != nil {
				return err
			}
			for activeRows.Next() {
				t, err := scanJoinedTicket(activeRows)
				if err != nil {
					activeRows.Close()
					return err
				}
				state.ActiveCalls = append(state.ActiveCalls, t)
			}
			if err := activeRows.Err(); err != nil {
				activeRows.Close()
				return err
			}
			activeRows.Close()

		}
		if view != application.DisplayActive {
			waitingTickets, err := results.Query()
			if err != nil {
				return err
			}
			for waitingTickets.Next() {
				var ticket application.DisplayWaitingTicket
				if err := waitingTickets.Scan(&ticket.Number, &ticket.Service, &ticket.ID, &ticket.Priority, &ticket.QueuedAt); err != nil {
					waitingTickets.Close()
					return err
				}
				state.WaitingTickets = append(state.WaitingTickets, ticket)
			}
			waitingTickets.Close()
			if err := waitingTickets.Err(); err != nil {
				return err
			}

		}
		if view == application.DisplayAll {
			recentRows, err := results.Query()
			if err != nil {
				return err
			}
			for recentRows.Next() {
				t, err := scanJoinedTicket(recentRows)
				if err != nil {
					recentRows.Close()
					return err
				}
				state.RecentCalls = append(state.RecentCalls, t)
			}
			if err := recentRows.Err(); err != nil {
				recentRows.Close()
				return err
			}
			recentRows.Close()

		}
		if view == application.DisplayActive {
			return results.Close()
		}
		waitRows, err := results.Query()
		if err != nil {
			return err
		}
		defer waitRows.Close()
		for waitRows.Next() {
			var wc application.ServiceWaitingCount
			if err := waitRows.Scan(&wc.ServiceID, &wc.ServiceName, &wc.ServiceNameMM, &wc.Prefix, &wc.WaitingCount); err != nil {
				return err
			}
			state.TotalWaiting += wc.WaitingCount
			state.WaitingCounts = append(state.WaitingCounts, wc)
		}
		if err := waitRows.Err(); err != nil {
			return err
		}
		return results.Close()
	})
	return state, err
}
