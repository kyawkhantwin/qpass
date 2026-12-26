package database

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/platform/observability"
)

var Transactions, Elapsed, Deadlocks atomic.Int64

// WithTransaction runs fn inside a PostgreSQL transaction with bounded rollback.
func WithTransaction(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, opts pgx.TxOptions, fn func(pgx.Tx) error) (result error) {
	started := time.Now()
	defer func() { Transactions.Add(1); Elapsed.Add(time.Since(started).Nanoseconds()) }()
	tx, err := pool.BeginTx(ctx, opts)
	if err != nil {
		return &observability.TransactionError{State: "NOT_STARTED", Err: &observability.StageError{Stage: "TRANSACTION_BEGIN", Err: err}}
	}
	committed := false
	commitAttempted := false
	defer func() {
		if committed {
			return
		}
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		rbErr := tx.Rollback(rollbackCtx)
		state := "UNKNOWN"
		if errors.Is(result, pgx.ErrTxCommitRollback) || (!commitAttempted && rbErr == nil) {
			state = "ROLLED_BACK"
		}
		if rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			if !commitAttempted {
				state = "ROLLBACK_FAILED"
			}
			observability.Log(ctx, logger, slog.LevelError, "database.rollback.failed", "Could not confirm rollback",
				append(observability.ErrorFields(rbErr), slog.String("transaction_state", state), slog.String("outcome", "FAILURE"))...)
		}
		var pgerr *pgconn.PgError
		if errors.As(result, &pgerr) && pgerr.Code == "40P01" {
			Deadlocks.Add(1)
		}
		if result != nil {
			result = &observability.TransactionError{State: state, Err: result}
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	commitAttempted = true
	if err := tx.Commit(ctx); err != nil {
		return &observability.StageError{Stage: "TRANSACTION_COMMIT", Err: err}
	}
	committed = true
	return nil
}
