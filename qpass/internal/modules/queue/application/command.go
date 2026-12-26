package application

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"qpass/internal/shared/identity"
)

type Command struct {
	BranchID, ActorID, RequestID string
	Fingerprint                  [32]byte
}

// command preserves the first committed response. A retry of a previously
// successful call must never select a second ticket, even after completion.
func (s Service) command(ctx context.Context, actor identity.Principal, branch, key string, args []string, result any, note *QueueNotification, fn func(TxRepository) error) error {
	if key == "" {
		return s.Repo.WithinTransaction(ctx, fn)
	}
	params, err := json.Marshal(append(args, actor.Role))
	if err != nil {
		return err
	}
	cmd := Command{branch, actor.Subject, key, sha256.Sum256(params)}
	return s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		*note = QueueNotification{}
		prior, err := tx.Reserve(ctx, cmd)
		if err != nil {
			return err
		}
		if prior != nil {
			return json.Unmarshal(prior, result)
		}
		if err := fn(tx); err != nil {
			return err
		}
		response, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return tx.Remember(ctx, cmd, response)
	})
}
