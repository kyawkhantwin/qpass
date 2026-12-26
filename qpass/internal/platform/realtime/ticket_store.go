package realtime

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"github.com/jackc/pgx/v5/pgxpool"
	"sync"
	"time"

	"qpass/internal/shared/identity"
)

type ConnectionTicket struct {
	Principal identity.Principal
	BranchID  string
	ExpiresAt time.Time
}

// TicketStore manages short-lived, single-use WebSocket connection tickets.
type TicketStore struct {
	db         *pgxpool.Pool
	mu         sync.Mutex
	entries    map[[32]byte]ConnectionTicket
	maxEntries int
	ttl        time.Duration
	now        func() time.Time
}

func NewTicketStore(ttl time.Duration, maxEntries int) *TicketStore {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	if maxEntries <= 0 {
		maxEntries = 10000
	}
	return &TicketStore{
		entries:    make(map[[32]byte]ConnectionTicket),
		maxEntries: maxEntries,
		ttl:        ttl,
		now:        time.Now,
	}
}

func (s *TicketStore) Issue(principal identity.Principal, branchID string) (token string, expiresInSeconds int, ok bool) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", 0, false
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(token))

	if s.db != nil {
		return token, max(1, int(s.ttl.Seconds())), s.store(digest, principal, branchID)
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneExpiredLocked(now)
	if len(s.entries) >= s.maxEntries {
		return "", 0, false
	}
	s.entries[digest] = ConnectionTicket{
		Principal: principal,
		BranchID:  branchID,
		ExpiresAt: now.Add(s.ttl),
	}
	return token, max(1, int(s.ttl.Seconds())), true
}

func (s *TicketStore) Consume(token string) (ConnectionTicket, bool) {
	if token == "" || len(token) > 128 {
		return ConnectionTicket{}, false
	}
	digest := sha256.Sum256([]byte(token))
	if s.db != nil {
		return s.take(digest)
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	ticket, ok := s.entries[digest]
	if !ok {
		return ConnectionTicket{}, false
	}
	delete(s.entries, digest)
	if !now.Before(ticket.ExpiresAt) {
		return ConnectionTicket{}, false
	}
	return ticket, true
}

func (s *TicketStore) pruneExpiredLocked(now time.Time) {
	for k, v := range s.entries {
		if !now.Before(v.ExpiresAt) {
			delete(s.entries, k)
		}
	}
}
