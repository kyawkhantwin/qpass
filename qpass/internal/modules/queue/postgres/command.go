package queuepostgres

import (
	"bytes"
	"context"
	"errors"

	"qpass/internal/modules/queue/application"
	"qpass/internal/shared/apperror"
)

// Under READ COMMITTED, a conflicting INSERT waits for that key alone.
// A fresh SELECT then sees the winner's result. Rollbacks release the key.
func (t txRepo) Reserve(ctx context.Context, c application.Command) ([]byte, error) {
	tag, err := t.Exec(ctx, `INSERT INTO queue_commands (branch_id,actor_id,request_id,fingerprint)
 VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, c.BranchID, c.ActorID, c.RequestID, c.Fingerprint[:])
	if err != nil || tag.RowsAffected() == 1 {
		return nil, err
	}
	var fingerprint, result []byte
	err = t.QueryRow(ctx, `SELECT fingerprint,result FROM queue_commands WHERE branch_id=$1 AND actor_id=$2 AND request_id=$3`, c.BranchID, c.ActorID, c.RequestID).Scan(&fingerprint, &result)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(fingerprint, c.Fingerprint[:]) {
		return nil, apperror.Conflict("IDEMPOTENCY_CONFLICT", "request_id was already used with different request parameters.")
	}
	if len(result) == 0 {
		return nil, errors.New("missing committed command response")
	}
	return result, nil
}
func (t txRepo) Remember(ctx context.Context, c application.Command, result []byte) error {
	tag, err := t.Exec(ctx, `UPDATE queue_commands SET result=$4 WHERE branch_id=$1 AND actor_id=$2 AND request_id=$3 AND result IS NULL`, c.BranchID, c.ActorID, c.RequestID, result)
	if err == nil && tag.RowsAffected() != 1 {
		return errors.New("missing command reservation")
	}
	return err
}
