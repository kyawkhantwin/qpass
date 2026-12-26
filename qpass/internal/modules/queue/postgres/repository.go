package queuepostgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"log/slog"
	"math/rand/v2"
	"qpass/internal/platform/outbox"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/modules/queue/application"
	"qpass/internal/modules/queue/domain"
	"qpass/internal/platform/database"
	"qpass/internal/platform/observability"
	"qpass/internal/shared/apperror"
)

type Repository struct {
	Delivery outbox.Route
	DB       *pgxpool.Pool
	Logger   *slog.Logger
}

type txRepo struct {
	pgx.Tx
	delivery outbox.Route
}

const ticketBaseCols = `
	qt.id::text, qt.branch_id::text, qt.original_service_id::text, qt.service_id::text,
	qt.counter_id::text, qt.served_by::text, qt.request_id::text,
	qt.creator_type, qt.creator_subject, qt.ticket_number, qt.sequence_number, qt.sequence_batch,
	qt.business_date::text, qt.status::text, qt.priority,
	qt.queued_at, qt.called_at, qt.started_at, qt.completed_at, qt.created_at, qt.updated_at`

const ticketJoinedCols = ticketBaseCols + `,
	COALESCE(s.name, ''), COALESCE(s.name_mm, ''), COALESCE(s.prefix, ''),
	COALESCE(c.code, ''), COALESCE(c.name, '')`

func scanBaseTicket(row pgx.Row) (domain.Ticket, error) {
	var t domain.Ticket
	var status string
	err := row.Scan(
		&t.ID, &t.BranchID, &t.OriginalServiceID, &t.ServiceID,
		&t.CounterID, &t.ServedBy, &t.RequestID,
		&t.CreatorType, &t.CreatorSubject, &t.TicketNumber, &t.SequenceNumber, &t.SequenceBatch,
		&t.BusinessDate, &status, &t.Priority,
		&t.QueuedAt, &t.CalledAt, &t.StartedAt, &t.CompletedAt, &t.CreatedAt, &t.UpdatedAt,
	)
	t.Status = domain.TicketStatus(status)
	return t, mapTicketError(err)
}

func scanJoinedTicket(row pgx.Row) (domain.Ticket, error) {
	var t domain.Ticket
	var status string
	err := row.Scan(
		&t.ID, &t.BranchID, &t.OriginalServiceID, &t.ServiceID,
		&t.CounterID, &t.ServedBy, &t.RequestID,
		&t.CreatorType, &t.CreatorSubject, &t.TicketNumber, &t.SequenceNumber, &t.SequenceBatch,
		&t.BusinessDate, &status, &t.Priority,
		&t.QueuedAt, &t.CalledAt, &t.StartedAt, &t.CompletedAt, &t.CreatedAt, &t.UpdatedAt,
		&t.ServiceName, &t.ServiceNameMM, &t.ServicePrefix,
		&t.CounterCode, &t.CounterName,
	)
	t.Status = domain.TicketStatus(status)
	return t, mapTicketError(err)
}

func mapTicketError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NotFound("Ticket not found.")
	}
	if database.IsUniqueViolation(err, "uq_counter_active_ticket") {
		return apperror.Conflict("COUNTER_BUSY", "Counter already has an active ticket.")
	}
	if database.IsUniqueViolation(err, "queue_tickets_request_id_key") {
		return apperror.Conflict("IDEMPOTENCY_CONFLICT", "request_id was already used with different parameters.")
	}
	if database.IsUniqueViolation(err, "queue_tickets_branch_id_business_date_ticket_number_key") ||
		database.IsUniqueViolation(err, "queue_tickets_branch_id_original_service_id_business_date_s_key") {
		return apperror.Duplicate("Duplicate ticket number or sequence.")
	}
	return err
}

func (r Repository) WithinTransaction(ctx context.Context, fn func(application.TxRepository) error) error {
	// Only retry a confirmed abort. An ambiguous commit must never replay a cashier command.
	for attempt := 0; ; attempt++ {
		err := database.WithTransaction(ctx, r.DB, r.Logger, pgx.TxOptions{}, func(tx pgx.Tx) error {
			return fn(txRepo{tx, r.Delivery})
		})
		var txerr *observability.TransactionError
		var pgerr *pgconn.PgError
		if attempt >= 2 || !errors.As(err, &txerr) || txerr.State != "ROLLED_BACK" || !errors.As(err, &pgerr) || (pgerr.Code != "40P01" && pgerr.Code != "40001") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10*time.Millisecond + rand.N(40*time.Millisecond)):
		}
	}
}

func (t txRepo) FindByRequestID(ctx context.Context, requestID string) (domain.Ticket, bool, error) {
	ticket, err := scanJoinedTicket(t.QueryRow(ctx, `
		SELECT `+ticketJoinedCols+`
		FROM queue_tickets qt
		JOIN services s ON s.branch_id = qt.branch_id AND s.id = qt.service_id
		LEFT JOIN counters c ON c.branch_id = qt.branch_id AND c.id = qt.counter_id
		WHERE qt.request_id = $1`, requestID))
	if errors.Is(err, apperror.NotFound("")) {
		return domain.Ticket{}, false, nil
	}
	if err != nil {
		return domain.Ticket{}, false, err
	}
	return ticket, true, nil
}

func (t txRepo) LockBranch(ctx context.Context, branchID string) (application.BranchInfo, error) {
	var b application.BranchInfo
	err := t.QueryRow(ctx, "SELECT id::text, code, name, timezone, is_active FROM branches WHERE id = $1 FOR SHARE", branchID).
		Scan(&b.ID, &b.Code, &b.Name, &b.Timezone, &b.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, apperror.NotFound("Branch not found.")
	}
	return b, err
}

func (t txRepo) LockService(ctx context.Context, b, id string) (application.ServiceState, error) {
	return t.service(ctx, b, id, " FOR UPDATE")
}

// Transfers share the target service lock with one another. Keep service
// availability stable until commit without taking an exclusive sequence lock.
func (t txRepo) TransferTarget(ctx context.Context, b, id string) (application.ServiceState, error) {
	return t.service(ctx, b, id, " FOR SHARE")
}
func (t txRepo) ServiceSummary(ctx context.Context, b, id string) (application.ServiceState, error) {
	return t.service(ctx, b, id, "")
}
func (t txRepo) service(ctx context.Context, branchID, serviceID, lock string) (application.ServiceState, error) {
	var s application.ServiceState
	err := t.QueryRow(ctx, `
		SELECT id::text, branch_id::text, name, COALESCE(name_mm, ''), prefix, is_active
		FROM services WHERE branch_id = $1 AND id = $2 `+lock, branchID, serviceID).
		Scan(&s.ID, &s.BranchID, &s.Name, &s.NameMM, &s.Prefix, &s.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, apperror.NotFound("Service not found.")
	}
	return s, err
}

func (t txRepo) NextServiceSequence(ctx context.Context, branchID, serviceID, businessDate string) (string, int, error) {
	var prefix string
	var seq int
	err := t.QueryRow(ctx, `
		UPDATE services
		SET
			last_number = CASE WHEN last_sequence_date = $2::date THEN last_number + 1 ELSE 1 END,
			sequence_batch = CASE WHEN last_sequence_date = $2::date THEN sequence_batch ELSE 1 END,
			last_sequence_date = $2::date,
			updated_at = clock_timestamp()
		WHERE id = $1
			AND branch_id = $3
			AND is_active = true
			AND (last_sequence_date IS NULL OR last_sequence_date <= $2::date)
		RETURNING prefix, last_number`,
		serviceID, businessDate, branchID,
	).Scan(&prefix, &seq)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, apperror.Conflict("SEQUENCE_DATE_CONFLICT", "Cannot generate ticket for an earlier business date.")
	}
	return prefix, seq, err
}

func (t txRepo) ResetServiceSequence(ctx context.Context, branchID, serviceID, businessDate string) (int, error) {
	var batch int
	err := t.QueryRow(ctx, `
		UPDATE services
		SET last_number = 0, sequence_batch = sequence_batch + 1,
			last_sequence_date = $3::date, updated_at = clock_timestamp()
		WHERE id = $1 AND branch_id = $2 AND is_active
		RETURNING sequence_batch`, serviceID, branchID, businessDate).Scan(&batch)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperror.Conflict("SEQUENCE_RESET_UNAVAILABLE", "Only an active service can reset its queue number.")
	}
	return batch, err
}

func (t txRepo) InsertTicket(ctx context.Context, p application.InsertTicketParams) (domain.Ticket, error) {
	return scanBaseTicket(t.QueryRow(ctx, `
		INSERT INTO queue_tickets AS qt (
			branch_id, original_service_id, service_id, request_id,
			creator_type, creator_subject, ticket_number, sequence_number,
			business_date, status, priority, sequence_batch
		) VALUES ($1, $2, $2, $3, $4, $5, $6, $7, $8::date, 'WAITING', $9,
			(SELECT sequence_batch FROM services WHERE id = $2 AND branch_id = $1))
		RETURNING `+ticketBaseCols,
		p.BranchID, p.ServiceID, p.RequestID,
		p.CreatorType, p.CreatorSubject, p.TicketNumber, p.SequenceNumber,
		p.BusinessDate, p.Priority,
	))
}

func (t txRepo) InsertEvent(ctx context.Context, p application.InsertEventParams) (domain.Event, error) {
	var ev domain.Event
	var evType string
	err := t.QueryRow(ctx, `
		WITH next_revision AS (
			INSERT INTO queue_branch_revisions (branch_id, revision) VALUES ($1, 1)
			ON CONFLICT (branch_id) DO UPDATE SET revision = queue_branch_revisions.revision + 1
			RETURNING revision
		)
		INSERT INTO queue_events (
			branch_id, ticket_id, counter_id, user_id, device_id, request_id, event_type, metadata, branch_revision
		) SELECT $1, $2, $3, $4, $5, $6, $7::queue_event_type, $8, revision FROM next_revision
		RETURNING id::text, branch_id::text, ticket_id::text, counter_id::text, user_id::text, device_id, request_id::text, event_type::text, metadata, created_at, branch_revision`,
		p.BranchID, p.TicketID, p.CounterID, p.UserID, p.DeviceID, p.RequestID, string(p.EventType), p.Metadata,
	).Scan(
		&ev.ID, &ev.BranchID, &ev.TicketID, &ev.CounterID, &ev.UserID,
		&ev.DeviceID, &ev.RequestID, &evType, &ev.Metadata, &ev.CreatedAt, &ev.BranchRevision,
	)
	ev.EventType = domain.EventType(evType)
	if err != nil {
		return ev, &observability.StageError{Stage: "AUDIT_PERSISTENCE", Err: err}
	}
	return ev, nil
}

func (t txRepo) LockCounterByOperator(ctx context.Context, branchID, userID string) (application.CounterState, error) {
	var c application.CounterState
	err := t.QueryRow(ctx, `
		SELECT id::text, branch_id::text, user_id::text, code, name, status, is_active
		FROM counters
		WHERE branch_id = $1 AND user_id = $2
		FOR UPDATE`, branchID, userID).
		Scan(&c.ID, &c.BranchID, &c.UserID, &c.Code, &c.Name, &c.Status, &c.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, apperror.NotFound("No counter assigned to this operator.")
	}
	return c, err
}

func (t txRepo) HasCounterActiveTicket(ctx context.Context, branchID, counterID string) (bool, error) {
	var busy bool
	err := t.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM queue_tickets
			WHERE branch_id = $1 AND counter_id = $2 AND status IN ('CALLED', 'SERVING')
		)`, branchID, counterID).Scan(&busy)
	return busy, err
}

func (t txRepo) SelectNextWaitingTicket(ctx context.Context, branchID, businessDate, counterID string) (domain.Ticket, bool, error) {
	ticket, err := scanBaseTicket(t.QueryRow(ctx, `
		SELECT `+ticketBaseCols+`
		FROM queue_tickets qt
		WHERE qt.branch_id = $1
			AND qt.business_date = $2::date
			AND qt.status = 'WAITING'
			AND EXISTS (
				SELECT 1 FROM counter_services cs
				WHERE cs.counter_id = $3
					AND cs.service_id = qt.service_id
					AND cs.branch_id = qt.branch_id
			)
		ORDER BY qt.priority DESC, qt.queued_at ASC, qt.id ASC
		LIMIT 1
		FOR UPDATE OF qt SKIP LOCKED`, branchID, businessDate, counterID))
	if errors.Is(err, apperror.NotFound("")) {
		return domain.Ticket{}, false, nil
	}
	if err != nil {
		return domain.Ticket{}, false, err
	}
	return ticket, true, nil
}

func (t txRepo) LockTicket(ctx context.Context, branchID, ticketID string) (domain.Ticket, error) {
	return scanBaseTicket(t.QueryRow(ctx, `
		SELECT `+ticketBaseCols+`
		FROM queue_tickets qt
		WHERE qt.branch_id = $1 AND qt.id = $2
		FOR UPDATE`, branchID, ticketID))
}

func (t txRepo) TransitionTicket(ctx context.Context, p application.TransitionTicketParams) (domain.Ticket, error) {
	const sql = `
		UPDATE queue_tickets AS qt SET
			status = $3::ticket_status,
			service_id = COALESCE($4, service_id),
			counter_id = CASE WHEN $5 THEN NULL ELSE COALESCE($6, counter_id) END,
			served_by = CASE WHEN $5 THEN NULL ELSE COALESCE($7, served_by) END,
			queued_at = CASE WHEN $8 THEN clock_timestamp() ELSE queued_at END,
			called_at = CASE WHEN $5 THEN NULL WHEN $9 IN ('CALL', 'RECALL') THEN clock_timestamp() ELSE called_at END,
			started_at = CASE WHEN $5 THEN NULL WHEN $9 = 'START' THEN clock_timestamp() ELSE started_at END,
			completed_at = CASE WHEN $9 = 'COMPLETE' THEN clock_timestamp() ELSE completed_at END,
			updated_at = clock_timestamp()
		WHERE qt.branch_id = $1 AND qt.id = $2
		RETURNING ` + ticketBaseCols
	return scanBaseTicket(t.QueryRow(ctx, sql,
		p.BranchID, p.TicketID, string(p.NextStatus), p.TargetService,
		p.ClearCounter, p.CounterID, p.ServedBy, p.ResetQueueTime, string(p.Action),
	))
}

func (t txRepo) Enqueue(ctx context.Context, n application.QueueNotification) error {
	return t.delivery.Insert(ctx, t.Tx, n)
}
