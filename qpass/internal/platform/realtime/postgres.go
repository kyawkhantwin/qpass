package realtime

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/shared/identity"
)

func NewSharedTicketStore(db *pgxpool.Pool, ttl time.Duration, limit int) *TicketStore {
	s := NewTicketStore(ttl, limit)
	s.db = db
	return s
}

// Principal intentionally omits verifier fields from public JSON.
type binding struct {
	Principal identity.Principal
	Branch    string
	Version   int
	Revision  string
	Expiry    time.Time
}

func (s *TicketStore) store(key [32]byte, p identity.Principal, branch string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(791012,8)"); err != nil {
		return false
	}
	if _, err = tx.Exec(ctx, "DELETE FROM websocket_tickets WHERE expires_at<=clock_timestamp()"); err != nil {
		return false
	}
	res, err := tx.Exec(ctx, `INSERT INTO websocket_tickets SELECT $1,$2,clock_timestamp()+$3::interval
 WHERE (SELECT count(*) FROM websocket_tickets)<$4`, key[:], binding{p, branch, p.Version, p.DeviceRevision, p.ExpiresAt}, s.ttl, s.maxEntries)
	return err == nil && res.RowsAffected() == 1 && tx.Commit(ctx) == nil
}
func (s *TicketStore) take(key [32]byte) (ConnectionTicket, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var b binding
	var expiry time.Time
	err := s.db.QueryRow(ctx, `DELETE FROM websocket_tickets WHERE digest=$1 AND expires_at>clock_timestamp() RETURNING binding,expires_at`, key[:]).Scan(&b, &expiry)
	if err != nil {
		return ConnectionTicket{}, false
	}
	p := b.Principal
	p.Version = b.Version
	p.DeviceRevision = b.Revision
	p.ExpiresAt = b.Expiry
	return ConnectionTicket{p, b.Branch, expiry}, true
}
