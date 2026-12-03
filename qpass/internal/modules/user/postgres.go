package user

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

type txRepo struct{ pgx.Tx }

const userColumns = "id::text, branch_id::text, username, display_name, role, is_active, token_version, created_at, updated_at"

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(
		&u.ID, &u.BranchID, &u.Username, &u.DisplayName, &u.Role,
		&u.Active, &u.TokenVersion, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperror.NotFound("User not found.")
	}
	if database.IsUniqueViolation(err, "users_username_key") {
		return u, apperror.Duplicate("Username already exists.")
	}
	if database.IsForeignKeyViolation(err, "") {
		return u, apperror.NotFound("Referenced branch not found.")
	}
	return u, err
}

func (p Postgres) List(ctx context.Context, branchID *string, limit, offset int) ([]User, int, error) {
	var total int
	items := make([]User, 0)
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		const countAll = "SELECT count(*) FROM users"
		const countBranch = "SELECT count(*) FROM users WHERE branch_id = $1"
		const listAll = "SELECT " + userColumns + " FROM users ORDER BY username, id LIMIT $1 OFFSET $2"
		const listBranch = "SELECT " + userColumns + " FROM users WHERE branch_id = $1 ORDER BY username, id LIMIT $2 OFFSET $3"

		var err error
		if branchID == nil {
			err = tx.QueryRow(ctx, countAll).Scan(&total)
		} else {
			err = tx.QueryRow(ctx, countBranch, *branchID).Scan(&total)
		}
		if err != nil {
			return err
		}

		var rows pgx.Rows
		if branchID == nil {
			rows, err = tx.Query(ctx, listAll, limit, offset)
		} else {
			rows, err = tx.Query(ctx, listBranch, *branchID, limit, offset)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			u, err := scanUser(rows)
			if err != nil {
				return err
			}
			items = append(items, u)
		}
		return rows.Err()
	})
	return items, total, err
}

func (p Postgres) Get(ctx context.Context, id string, branchID *string) (User, error) {
	if branchID == nil {
		return scanUser(p.DB.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id))
	}
	return scanUser(p.DB.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1 AND branch_id = $2", id, *branchID))
}

func (p Postgres) Create(ctx context.Context, input CreateInput) (User, error) {
	var created User
	err := database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if input.BranchID != nil {
			var active bool
			err := tx.QueryRow(ctx, "SELECT is_active FROM branches WHERE id = $1 FOR SHARE", *input.BranchID).Scan(&active)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.NotFound("Branch not found.")
			}
			if err != nil {
				return err
			}
			if !active {
				return apperror.Conflict("BRANCH_INACTIVE", "Cannot create user in an inactive branch.")
			}
		}
		var err error
		created, err = scanUser(tx.QueryRow(ctx, `
			INSERT INTO users (branch_id, username, display_name, password_hash, role)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING `+userColumns,
			input.BranchID, input.Username, input.DisplayName, input.PasswordHash, input.Role,
		))
		return err
	})
	return created, err
}

func (p Postgres) WithinTransaction(ctx context.Context, fn func(TxRepository) error) error {
	return database.WithTransaction(ctx, p.DB, p.Logger, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(txRepo{tx})
	})
}

func (t txRepo) Lock(ctx context.Context, id string) (User, error) {
	return scanUser(t.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1 FOR UPDATE", id))
}

func (t txRepo) BranchExistsAndActive(ctx context.Context, branchID string) (bool, bool, error) {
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

func (t txRepo) HasCounterAssignment(ctx context.Context, userID string) (bool, bool, error) {
	var assigned, openOrBusy bool
	err := t.QueryRow(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM counters WHERE user_id = $1),
			EXISTS (SELECT 1 FROM counters WHERE user_id = $1 AND status <> 'CLOSED')
				OR EXISTS (SELECT 1 FROM queue_tickets WHERE served_by = $1 AND status IN ('CALLED', 'SERVING'))`,
		userID,
	).Scan(&assigned, &openOrBusy)
	return assigned, openOrBusy, err
}

func (t txRepo) Update(ctx context.Context, id string, input UpdateInput) (User, error) {
	const sql = `
		UPDATE users SET
			display_name = COALESCE($2, display_name),
			role = COALESCE($3, role),
			branch_id = CASE WHEN $4 THEN NULL ELSE COALESCE($5, branch_id) END,
			is_active = COALESCE($6, is_active),
			password_hash = COALESCE($7, password_hash),
			token_version = CASE WHEN $8 THEN token_version + 1 ELSE token_version END,
			updated_at = clock_timestamp()
		WHERE id = $1
		RETURNING ` + userColumns
	return scanUser(t.QueryRow(ctx, sql,
		id, input.DisplayName, input.Role, input.ClearBranchID, input.BranchID,
		input.Active, input.PasswordHash, input.IncrementTokenVer,
	))
}
