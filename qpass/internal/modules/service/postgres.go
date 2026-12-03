package service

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

const serviceColumns = `id::text, branch_id::text, name, name_mm, prefix, display_order, is_active, last_number, last_sequence_date::text, created_at, updated_at`

func scanService(row pgx.Row) (QueueService, error) {
	var s QueueService
	err := row.Scan(
		&s.ID, &s.BranchID, &s.Name, &s.NameMM, &s.Prefix,
		&s.DisplayOrder, &s.Active, &s.LastNumber, &s.LastSequenceDate,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, apperror.NotFound("Service not found.")
	}
	if database.IsUniqueViolation(err, "services_branch_id_prefix_key") {
		return s, apperror.Duplicate("Service prefix already exists in this branch.")
	}
	return s, err
}

func (p Postgres) List(ctx context.Context, branchID string, activeOnly bool, limit, offset int) ([]QueueService, int, error) {
	var total int
	items := make([]QueueService, 0)
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		const countAll = "SELECT count(*) FROM services WHERE branch_id = $1"
		const countActive = "SELECT count(*) FROM services WHERE branch_id = $1 AND is_active = true"
		const listAll = "SELECT " + serviceColumns + " FROM services WHERE branch_id = $1 ORDER BY display_order ASC, name ASC, id ASC LIMIT $2 OFFSET $3"
		const listActive = "SELECT " + serviceColumns + " FROM services WHERE branch_id = $1 AND is_active = true ORDER BY display_order ASC, name ASC, id ASC LIMIT $2 OFFSET $3"

		countSQL, listSQL := countAll, listAll
		if activeOnly {
			countSQL, listSQL = countActive, listActive
		}
		if err := tx.QueryRow(ctx, countSQL, branchID).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, listSQL, branchID, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanService(rows)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	return items, total, err
}

func (p Postgres) Get(ctx context.Context, branchID, id string) (QueueService, error) {
	return scanService(p.DB.QueryRow(ctx, "SELECT "+serviceColumns+" FROM services WHERE branch_id = $1 AND id = $2", branchID, id))
}

func (p Postgres) BranchActive(ctx context.Context, branchID string) (bool, bool, error) {
	var active bool
	err := p.DB.QueryRow(ctx, "SELECT is_active FROM branches WHERE id = $1", branchID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, active, nil
}

func (p Postgres) Create(ctx context.Context, input CreateInput) (QueueService, error) {
	var created QueueService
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
			return apperror.Conflict("BRANCH_INACTIVE", "Cannot create service in an inactive branch.")
		}
		created, err = scanService(tx.QueryRow(ctx, `
			INSERT INTO services (branch_id, name, name_mm, prefix, display_order)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING `+serviceColumns,
			input.BranchID, input.Name, input.NameMM, input.Prefix, input.DisplayOrder,
		))
		return err
	})
	return created, err
}

func (p Postgres) Update(ctx context.Context, branchID, id string, input UpdateInput) (QueueService, error) {
	const sql = `
		UPDATE services SET
			name = COALESCE($3, name),
			name_mm = CASE WHEN $4 THEN NULL ELSE COALESCE($5, name_mm) END,
			prefix = COALESCE($6, prefix),
			display_order = COALESCE($7, display_order),
			is_active = COALESCE($8, is_active),
			updated_at = clock_timestamp()
		WHERE branch_id = $1 AND id = $2
		RETURNING ` + serviceColumns
	return scanService(p.DB.QueryRow(ctx, sql,
		branchID, id, input.Name, input.ClearNameMM, input.NameMM,
		input.Prefix, input.DisplayOrder, input.Active,
	))
}
