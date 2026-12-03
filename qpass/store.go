package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errConflict = errors.New("request or ticket state conflicts with the operation")

type createTicket struct {
	BranchID     string `json:"branch_id"`
	ServiceID    string `json:"service_id"`
	RequestID    string `json:"request_id"`
	TicketNumber string `json:"ticket_number"`
	BusinessDate string `json:"business_date"`
	Priority     int32  `json:"priority"`
}

type ticketAction struct {
	EventType string          `json:"event_type"`
	CounterID *string         `json:"counter_id"`
	UserID    *string         `json:"user_id"`
	ServiceID *string         `json:"service_id"`
	Metadata  json.RawMessage `json:"metadata"`
}

type store struct{ db *pgxpool.Pool }

func (s store) create(ctx context.Context, input createTicket) (json.RawMessage, bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	var ticket json.RawMessage
	err = tx.QueryRow(ctx, `
		INSERT INTO queue_tickets AS t
			(id, branch_id, service_id, request_id, ticket_number, business_date,
			 priority, queued_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now(), now(), now())
		ON CONFLICT (request_id) DO NOTHING
		RETURNING to_jsonb(t)`, input.BranchID, input.ServiceID, input.RequestID,
		input.TicketNumber, input.BusinessDate, input.Priority).Scan(&ticket)
	if errors.Is(err, pgx.ErrNoRows) {
		// Compare against the creation event because transfer can change the current service.
		var original createTicket
		var metadata json.RawMessage
		err = tx.QueryRow(ctx, `
			SELECT to_jsonb(t), e.metadata
			FROM queue_tickets t
			JOIN queue_events e ON e.ticket_id = t.id AND e.event_type = 'CREATED'
			WHERE t.request_id = $1
			ORDER BY e.created_at, e.id LIMIT 1`, input.RequestID).Scan(&ticket, &metadata)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, errConflict
		}
		if err != nil {
			return nil, false, err
		}
		if json.Unmarshal(metadata, &original) != nil || original != input {
			return nil, false, errConflict
		}
		return ticket, false, tx.Commit(ctx)
	}
	if err != nil {
		return nil, false, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO queue_events (id, ticket_id, event_type, metadata)
		SELECT gen_random_uuid(), id, 'CREATED', $2
		FROM queue_tickets WHERE request_id = $1`, input.RequestID, input)
	if err != nil {
		return nil, false, err
	}
	return ticket, true, tx.Commit(ctx)
}

func nextStatus(current, event string) (string, bool) {
	switch event {
	case "CALLED":
		return "CALLED", current == "WAITING"
	case "RECALLED":
		return "CALLED", current == "CALLED"
	case "STARTED":
		return "SERVING", current == "CALLED"
	case "COMPLETED":
		return "COMPLETED", current == "SERVING"
	case "SKIPPED":
		return "SKIPPED", current == "CALLED"
	case "REQUEUED":
		return "WAITING", current == "CALLED" || current == "SKIPPED"
	case "TRANSFERRED":
		return "WAITING", current == "WAITING" || current == "CALLED" || current == "SERVING"
	case "CANCELLED":
		return "CANCELLED", current == "WAITING" || current == "CALLED" || current == "SERVING" || current == "SKIPPED"
	default:
		return "", false
	}
}

func (s store) act(ctx context.Context, id string, action ticketAction) (json.RawMessage, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var current, serviceID string
	var counterID *string
	err = tx.QueryRow(ctx, `
		SELECT status::text, service_id::text, counter_id::text
		FROM queue_tickets WHERE id = $1 FOR UPDATE`, id).Scan(&current, &serviceID, &counterID)
	if err != nil {
		return nil, err
	}
	status, allowed := nextStatus(current, action.EventType)
	if !allowed || (action.EventType == "TRANSFERRED" && *action.ServiceID == serviceID) {
		return nil, errConflict
	}

	if action.EventType == "TRANSFERRED" {
		var metadata map[string]json.RawMessage
		if err := json.Unmarshal(action.Metadata, &metadata); err != nil && len(action.Metadata) != 0 {
			return nil, err
		}
		if metadata == nil {
			metadata = make(map[string]json.RawMessage)
		}
		metadata["from_service_id"], _ = json.Marshal(serviceID)
		metadata["to_service_id"], _ = json.Marshal(action.ServiceID)
		action.Metadata, err = json.Marshal(metadata)
		if err != nil {
			return nil, err
		}
	}

	var ticket json.RawMessage
	err = tx.QueryRow(ctx, `
		UPDATE queue_tickets AS t SET
			status = $2::ticket_status,
			service_id = COALESCE($3, service_id),
			counter_id = CASE WHEN $2::ticket_status = 'WAITING' THEN NULL ELSE COALESCE($4, counter_id) END,
			served_by = CASE WHEN $2::ticket_status = 'WAITING' THEN NULL
				WHEN $5 = 'STARTED' THEN COALESCE($6, served_by) ELSE served_by END,
			queued_at = CASE WHEN $2::ticket_status = 'WAITING' THEN clock_timestamp() ELSE queued_at END,
			called_at = CASE WHEN $2::ticket_status = 'WAITING' THEN NULL WHEN $5 IN ('CALLED', 'RECALLED') THEN clock_timestamp() ELSE called_at END,
			started_at = CASE WHEN $2::ticket_status = 'WAITING' THEN NULL WHEN $5 = 'STARTED' THEN clock_timestamp() ELSE started_at END,
			completed_at = CASE WHEN $5 = 'COMPLETED' THEN clock_timestamp() ELSE completed_at END,
			updated_at = clock_timestamp()
		WHERE id = $1 RETURNING to_jsonb(t)`, id, status, action.ServiceID,
		action.CounterID, action.EventType, action.UserID).Scan(&ticket)
	if err != nil {
		return nil, err
	}
	if action.CounterID != nil {
		counterID = action.CounterID
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO queue_events (id, ticket_id, counter_id, user_id, event_type, metadata, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, clock_timestamp())`,
		id, counterID, action.UserID, action.EventType, action.Metadata)
	if err != nil {
		return nil, err
	}
	return ticket, tx.Commit(ctx)
}

func (s store) get(ctx context.Context, id string) (json.RawMessage, error) {
	var ticket json.RawMessage
	err := s.db.QueryRow(ctx, "SELECT to_jsonb(t) FROM queue_tickets t WHERE id = $1", id).Scan(&ticket)
	return ticket, err
}

func (s store) list(ctx context.Context, branch, service, date, status string, limit, offset int) ([]json.RawMessage, error) {
	return s.query(ctx, `
		SELECT to_jsonb(t) FROM queue_tickets t
		WHERE branch_id = $1 AND service_id = $2 AND business_date = $3
			AND (NULLIF($4, '')::ticket_status IS NULL OR status = NULLIF($4, '')::ticket_status)
		ORDER BY priority DESC, queued_at ASC NULLS LAST, id
		LIMIT $5 OFFSET $6`, branch, service, date, status, limit, offset)
}

func (s store) events(ctx context.Context, id string, limit, offset int) ([]json.RawMessage, error) {
	return s.query(ctx, `
		SELECT to_jsonb(e) FROM queue_events e
		WHERE ticket_id = $1 ORDER BY created_at, id LIMIT $2 OFFSET $3`, id, limit, offset)
}

func (s store) query(ctx context.Context, sql string, args ...any) ([]json.RawMessage, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	results, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
	if err != nil {
		return nil, fmt.Errorf("collect rows: %w", err)
	}
	if results == nil {
		results = []json.RawMessage{}
	}
	return results, nil
}
