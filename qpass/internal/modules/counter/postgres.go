package counter

import (
	"context"
	"errors"
	"log/slog"
	"qpass/internal/platform/outbox"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/platform/database"
	"qpass/internal/shared/apperror"
)

type Postgres struct {
	Delivery outbox.Route
	DB       *pgxpool.Pool
	Logger   *slog.Logger
}

type txRepo struct {
	pgx.Tx
	delivery outbox.Route
}

const counterColumns = `id::text, branch_id::text, user_id::text, code, name, status, is_active, created_at, updated_at`

func scanCounter(row pgx.Row) (Counter, error) {
	var c Counter
	err := row.Scan(
		&c.ID, &c.BranchID, &c.UserID, &c.Code, &c.Name,
		&c.Status, &c.Active, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, apperror.NotFound("Counter not found.")
	}
	if database.IsUniqueViolation(err, "counters_branch_id_code_key") {
		return c, apperror.Duplicate("Counter code already exists in this branch.")
	}
	if database.IsUniqueViolation(err, "uq_counter_operator") {
		return c, apperror.Conflict("OPERATOR_ALREADY_ASSIGNED", "Operator is already assigned to another counter.")
	}
	return c, err
}

func (p Postgres) List(ctx context.Context, branchID string, limit, offset int) ([]Counter, int, error) {
	var total int
	items := make([]Counter, 0)
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM counters WHERE branch_id = $1", branchID).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+counterColumns+" FROM counters WHERE branch_id = $1 ORDER BY code ASC, id ASC LIMIT $2 OFFSET $3", branchID, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		ids := make([]string, 0)
		for rows.Next() {
			c, err := scanCounter(rows)
			if err != nil {
				return err
			}
			c.ServiceIDs = []string{}
			items = append(items, c)
			ids = append(ids, c.ID)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		svcMap, err := fetchServicesForCounters(ctx, tx, branchID, ids)
		if err != nil {
			return err
		}
		for i := range items {
			if svcs, ok := svcMap[items[i].ID]; ok {
				items[i].Services = svcs
				items[i].ServiceIDs = make([]string, len(svcs))
				for j, s := range svcs {
					items[i].ServiceIDs[j] = s.ID
				}
			}
		}
		return nil
	})
	return items, total, err
}

func (p Postgres) Get(ctx context.Context, branchID, id string) (Counter, error) {
	var c Counter
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		c, err = txRepo{tx, p.Delivery}.GetWithServices(ctx, branchID, id)
		return err
	})
	return c, err
}

func (p Postgres) GetByOperator(ctx context.Context, branchID, userID string) (Counter, error) {
	var c Counter
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		c, err = scanCounter(tx.QueryRow(ctx, "SELECT "+counterColumns+" FROM counters WHERE branch_id = $1 AND user_id = $2", branchID, userID))
		if err != nil {
			return err
		}
		return hydrateServices(ctx, tx, branchID, &c)
	})
	return c, err
}

func (p Postgres) Create(ctx context.Context, input CreateInput) (Counter, error) {
	var created Counter
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var active bool
		err := tx.QueryRow(ctx, "SELECT is_active FROM branches WHERE id = $1 FOR SHARE", input.BranchID).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NotFound("Branch not found.")
		}
		if err != nil {
			return err
		}
		if !active {
			return apperror.Conflict("BRANCH_INACTIVE", "Cannot create counter in an inactive branch.")
		}
		created, err = scanCounter(tx.QueryRow(ctx, `
			INSERT INTO counters (branch_id, code, name)
			VALUES ($1, $2, $3)
			RETURNING `+counterColumns,
			input.BranchID, input.Code, input.Name,
		))
		if err != nil {
			return err
		}
		created.ServiceIDs = []string{}
		return nil
	})
	return created, err
}

func (p Postgres) WithinTransaction(ctx context.Context, fn func(TxRepository) error) error {
	return database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(txRepo{tx, p.Delivery})
	})
}

func (t txRepo) Lock(ctx context.Context, branchID, id string) (Counter, error) {
	return scanCounter(t.QueryRow(ctx, "SELECT "+counterColumns+" FROM counters WHERE branch_id = $1 AND id = $2 FOR UPDATE", branchID, id))
}

func (t txRepo) LockByOperator(ctx context.Context, branchID, userID string) (Counter, error) {
	return scanCounter(t.QueryRow(ctx, "SELECT "+counterColumns+" FROM counters WHERE branch_id = $1 AND user_id = $2 FOR UPDATE", branchID, userID))
}

func (t txRepo) HasActiveTicket(ctx context.Context, branchID, counterID string) (bool, error) {
	var busy bool
	err := t.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM queue_tickets
			WHERE branch_id = $1 AND counter_id = $2 AND status IN ('CALLED', 'SERVING')
		)`, branchID, counterID).Scan(&busy)
	return busy, err
}

func (t txRepo) BranchActive(ctx context.Context, branchID string) (bool, bool, error) {
	var active bool
	err := t.QueryRow(ctx, "SELECT is_active FROM branches WHERE id = $1 FOR SHARE", branchID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, active, nil
}

func (t txRepo) Update(ctx context.Context, branchID, id string, input UpdateInput) (Counter, error) {
	c, err := scanCounter(t.QueryRow(ctx, `
		UPDATE counters SET
			code = COALESCE($3, code),
			name = COALESCE($4, name),
			is_active = COALESCE($5, is_active),
			updated_at = clock_timestamp()
		WHERE branch_id = $1 AND id = $2
		RETURNING `+counterColumns, branchID, id, input.Code, input.Name, input.Active))
	if err != nil {
		return c, err
	}
	if err := hydrateServices(ctx, t.Tx, branchID, &c); err != nil {
		return c, err
	}
	return c, nil
}

func (t txRepo) UpdateStatus(ctx context.Context, branchID, id, previous, status string) (Counter, error) {
	c, err := scanCounter(t.QueryRow(ctx, `
		UPDATE counters SET status = $3, updated_at = clock_timestamp()
		WHERE branch_id = $1 AND id = $2
		RETURNING `+counterColumns, branchID, id, status))
	if err != nil {
		return c, err
	}
	if err := hydrateServices(ctx, t.Tx, branchID, &c); err != nil {
		return c, err
	}
	return c, t.delivery.Counter(ctx, t.Tx, branchID, id, c.Code, previous, status, c.UserID)
}

func (t txRepo) LockOperator(ctx context.Context, userID string) (OperatorCandidate, error) {
	var u OperatorCandidate
	err := t.QueryRow(ctx, "SELECT id::text, branch_id::text, role, is_active FROM users WHERE id = $1 FOR SHARE", userID).
		Scan(&u.ID, &u.BranchID, &u.Role, &u.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperror.NotFound("Operator user not found.")
	}
	return u, err
}

func (t txRepo) SetOperator(ctx context.Context, branchID, id string, userID *string) (Counter, error) {
	c, err := scanCounter(t.QueryRow(ctx, `
		UPDATE counters SET user_id = $3, updated_at = clock_timestamp()
		WHERE branch_id = $1 AND id = $2
		RETURNING `+counterColumns, branchID, id, userID))
	if err != nil {
		return c, err
	}
	if err := hydrateServices(ctx, t.Tx, branchID, &c); err != nil {
		return c, err
	}
	return c, nil
}

func (t txRepo) CountValidBranchServices(ctx context.Context, branchID string, serviceIDs []string) (int, error) {
	if len(serviceIDs) == 0 {
		return 0, nil
	}
	var count int
	err := t.QueryRow(ctx, `
		SELECT count(*) FROM services
		WHERE branch_id = $1 AND id = ANY($2::uuid[])`,
		branchID, serviceIDs,
	).Scan(&count)
	return count, err
}

func (t txRepo) ReplaceServices(ctx context.Context, branchID, counterID string, serviceIDs []string) error {
	if _, err := t.Exec(ctx, "DELETE FROM counter_services WHERE branch_id = $1 AND counter_id = $2", branchID, counterID); err != nil {
		return err
	}
	for _, svcID := range serviceIDs {
		if _, err := t.Exec(ctx, `
			INSERT INTO counter_services (branch_id, counter_id, service_id)
			VALUES ($1, $2, $3)`, branchID, counterID, svcID); err != nil {
			return err
		}
	}
	return nil
}

func (t txRepo) GetWithServices(ctx context.Context, branchID, id string) (Counter, error) {
	c, err := scanCounter(t.QueryRow(ctx, "SELECT "+counterColumns+" FROM counters WHERE branch_id = $1 AND id = $2", branchID, id))
	if err != nil {
		return c, err
	}
	if err := hydrateServices(ctx, t.Tx, branchID, &c); err != nil {
		return c, err
	}
	return c, nil
}

func hydrateServices(ctx context.Context, q database.Executor, branchID string, c *Counter) error {
	svcMap, err := fetchServicesForCounters(ctx, q, branchID, []string{c.ID})
	if err != nil {
		return err
	}
	svcs := svcMap[c.ID]
	c.Services = svcs
	c.ServiceIDs = make([]string, len(svcs))
	for i, s := range svcs {
		c.ServiceIDs[i] = s.ID
	}
	return nil
}

func fetchServicesForCounters(ctx context.Context, q database.Executor, branchID string, counterIDs []string) (map[string][]ServiceSummary, error) {
	rows, err := q.Query(ctx, `
		SELECT cs.counter_id::text, s.id::text, s.name, COALESCE(s.name_mm, ''), s.prefix, s.is_active
		FROM counter_services cs
		JOIN services s ON s.branch_id = cs.branch_id AND s.id = cs.service_id
		WHERE cs.branch_id = $1 AND cs.counter_id = ANY($2::uuid[])
		ORDER BY s.display_order ASC, s.name ASC, s.id ASC`, branchID, counterIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string][]ServiceSummary)
	for rows.Next() {
		var counterID string
		var svc ServiceSummary
		if err := rows.Scan(&counterID, &svc.ID, &svc.Name, &svc.NameMM, &svc.Prefix, &svc.Active); err != nil {
			return nil, err
		}
		result[counterID] = append(result[counterID], svc)
	}
	return result, rows.Err()
}
