package branch

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct{ DB *pgxpool.Pool }
type statusTx struct{ pgx.Tx }

const columns = "id::text, code, name, timezone, is_active"

func scan(row pgx.Row) (Branch, error) {
	var b Branch
	err := row.Scan(&b.ID, &b.Code, &b.Name, &b.Timezone, &b.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "branches_code_key" {
		return b, ErrDuplicate
	}
	return b, err
}

func (p Postgres) List(ctx context.Context, limit, offset int) ([]Branch, int, error) {
	var total int
	results := make([]Branch, 0)
	err := pgx.BeginTxFunc(ctx, p.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM branches").Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+columns+" FROM branches ORDER BY code,id LIMIT $1 OFFSET $2", limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, err := scan(rows)
			if err != nil {
				return err
			}
			results = append(results, b)
		}
		return rows.Err()
	})
	return results, total, err
}

func (p Postgres) Get(ctx context.Context, id string) (Branch, error) {
	return scan(p.DB.QueryRow(ctx, "SELECT "+columns+" FROM branches WHERE id=$1", id))
}
func (p Postgres) Create(ctx context.Context, c Change) (Branch, error) {
	return scan(p.DB.QueryRow(ctx, "INSERT INTO branches(code,name,timezone) VALUES($1,$2,$3) RETURNING "+columns, c.Code, c.Name, c.Timezone))
}
func (p Postgres) Update(ctx context.Context, id string, c Change) (Branch, error) {
	return scan(p.DB.QueryRow(ctx, `UPDATE branches SET code=COALESCE($2,code),name=COALESCE($3,name),
		timezone=COALESCE($4,timezone),updated_at=clock_timestamp() WHERE id=$1 RETURNING `+columns, id, c.Code, c.Name, c.Timezone))
}
func (p Postgres) WithinTransaction(ctx context.Context, fn func(StatusRepository) error) error {
	return pgx.BeginFunc(ctx, p.DB, func(tx pgx.Tx) error { return fn(statusTx{tx}) })
}
func (tx statusTx) Lock(ctx context.Context, id string) (Branch, error) {
	return scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM branches WHERE id=$1 FOR UPDATE", id))
}
func (tx statusTx) HasOpenOperations(ctx context.Context, id string) (bool, error) {
	var open bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM queue_tickets WHERE branch_id=$1 AND status IN ('WAITING','CALLED','SERVING','SKIPPED'))
		OR EXISTS (SELECT 1 FROM counters WHERE branch_id=$1 AND status <> 'CLOSED')`, id).Scan(&open)
	return open, err
}
func (tx statusTx) SetStatus(ctx context.Context, id string, active bool) (Branch, error) {
	return scan(tx.QueryRow(ctx, "UPDATE branches SET is_active=$2,updated_at=clock_timestamp() WHERE id=$1 RETURNING "+columns, id, active))
}
