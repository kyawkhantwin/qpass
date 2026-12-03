package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct{ DB *pgxpool.Pool }

const accountQuery = `
	SELECT u.id::text, u.role, COALESCE(u.branch_id::text, ''), u.token_version,
		u.password_hash, u.is_active AND (u.branch_id IS NULL OR COALESCE(b.is_active,false))
	FROM users u LEFT JOIN branches b ON b.id=u.branch_id `

func (p Postgres) ByUsername(ctx context.Context, username string) (Account, error) {
	return account(p.DB.QueryRow(ctx, accountQuery+"WHERE u.username=$1", username))
}

func (p Postgres) ByID(ctx context.Context, id string) (Account, error) {
	return account(p.DB.QueryRow(ctx, accountQuery+"WHERE u.id=$1", id))
}

func account(row pgx.Row) (Account, error) {
	var a Account
	a.Principal.ActorType = "USER"
	err := row.Scan(&a.Principal.Subject, &a.Principal.Role, &a.Principal.BranchID,
		&a.Principal.Version, &a.PasswordHash, &a.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, nil
	}
	return a, err
}

func (p Postgres) BranchActive(ctx context.Context, branch string) (bool, error) {
	var active bool
	err := p.DB.QueryRow(ctx, "SELECT is_active FROM branches WHERE id=$1", branch).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return active, err
}

func (p Postgres) ChangePassword(ctx context.Context, id string, version int, hash string) (bool, error) {
	tag, err := p.DB.Exec(ctx, `UPDATE users SET password_hash=$3, token_version=token_version+1, updated_at=clock_timestamp()
		WHERE id=$1 AND token_version=$2 AND is_active`, id, version, hash)
	return tag.RowsAffected() == 1, err
}

func (p Postgres) Revoke(ctx context.Context, id string, version int) (bool, error) {
	tag, err := p.DB.Exec(ctx, `UPDATE users SET token_version=token_version+1, updated_at=clock_timestamp()
		WHERE id=$1 AND token_version=$2 AND is_active`, id, version)
	return tag.RowsAffected() == 1, err
}
