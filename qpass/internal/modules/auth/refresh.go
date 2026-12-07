package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"qpass/internal/platform/httpapi"
	"qpass/internal/shared/identity"
)

const refreshTTL = 12 * time.Hour

func (s *Service) issueRefresh(ctx context.Context, principal identity.Principal) (string, error) {
	store, ok := s.repo.(Postgres)
	if !ok {
		return "", errors.New("staff refresh storage unavailable")
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	hash := sha256.Sum256([]byte(token))
	_, err := store.DB.Exec(ctx, `INSERT INTO staff_refresh_tokens (token_hash, user_id, token_version, expires_at)
		VALUES ($1, $2, $3, $4)`, hash[:], principal.Subject, principal.Version, time.Now().Add(refreshTTL))
	return token, err
}

func (h HTTP) refresh(revoke bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var input struct {
			Token string `json:"refresh_token"`
		}
		if !httpapi.Decode(w, r, &input, h.maxBody) {
			return
		}
		if len(input.Token) != 43 {
			h.failure(w, r, ErrUnauthorized)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
		defer cancel()
		store, ok := h.service.repo.(Postgres)
		if !ok {
			h.failure(w, r, errors.New("staff refresh storage unavailable"))
			return
		}
		hash := sha256.Sum256([]byte(input.Token))
		if revoke {
			_, err := store.DB.Exec(ctx, "DELETE FROM staff_refresh_tokens WHERE token_hash=$1", hash[:])
			h.mutation(w, r, err)
			return
		}
		var id string
		var version int
		err := store.DB.QueryRow(ctx, `SELECT user_id::text, token_version FROM staff_refresh_tokens
			WHERE token_hash=$1 AND expires_at > now()`, hash[:]).Scan(&id, &version)
		if errors.Is(err, pgx.ErrNoRows) {
			err = ErrUnauthorized
		}
		if err != nil {
			h.failure(w, r, err)
			return
		}
		account, err := store.ByID(ctx, id)
		if err != nil {
			h.failure(w, r, err)
			return
		}
		if !account.Active || account.Principal.Version != version {
			h.failure(w, r, ErrUnauthorized)
			return
		}
		token, err := h.service.tokens.Issue(account.Principal, h.service.userTTL)
		if err != nil {
			h.failure(w, r, err)
			return
		}
		httpapi.Success(w, r, 200, map[string]any{"access_token": token, "token_type": "Bearer", "principal": account.Principal})
	}
}
