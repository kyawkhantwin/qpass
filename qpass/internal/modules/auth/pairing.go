package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"qpass/internal/platform/httpapi"
	"qpass/internal/shared/identity"
)

func pairingHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func (h HTTP) createDisplayCode(w http.ResponseWriter, r *http.Request, p identity.Principal) {
	if p.Role != identity.Admin && p.Role != identity.SuperAdmin {
		httpapi.Error(w, r, 403, "FORBIDDEN", "Administrator access required.")
		return
	}
	var input struct {
		Branch string `json:"branch_id"`
		Name   string `json:"name"`
	}
	if !httpapi.Decode(w, r, &input, h.maxBody) {
		return
	}
	branch, err := uuid.Parse(input.Branch)
	name := strings.TrimSpace(input.Name)
	if err != nil || name == "" || len(name) > 100 {
		httpapi.Error(w, r, 422, "INVALID_DISPLAY", "Choose a branch and enter a display name.")
		return
	}
	if p.Role == identity.Admin && branch.String() != p.BranchID {
		httpapi.Error(w, r, 403, "FORBIDDEN", "Branch access denied.")
		return
	}
	repo, ok := h.service.repo.(Postgres)
	if !ok {
		httpapi.Error(w, r, 503, "PAIRING_UNAVAILABLE", "Display pairing unavailable.")
		return
	}
	var secret [24]byte
	if _, err := rand.Read(secret[:]); err != nil {
		httpapi.Error(w, r, 503, "PAIRING_UNAVAILABLE", "Display pairing unavailable.")
		return
	}
	code := hex.EncodeToString(secret[:])
	tag, err := repo.DB.Exec(r.Context(), `
		INSERT INTO paired_displays (branch_id, name, code_hash, expires_at)
		SELECT id, $2, $3, now() + interval '10 minutes' FROM branches WHERE id = $1 AND is_active
	`, branch.String(), name, pairingHash(code))
	if err != nil || tag.RowsAffected() != 1 {
		httpapi.Error(w, r, 422, "INVALID_DISPLAY", "Could not create a code for this branch.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.Success(w, r, 201, map[string]string{"code": code})
}

func (h HTTP) redeemDisplayCode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code string `json:"code"`
	}
	if !httpapi.Decode(w, r, &input, h.maxBody) {
		return
	}
	repo, ok := h.service.repo.(Postgres)
	if !ok || len(input.Code) != 48 {
		httpapi.Error(w, r, 401, "PAIRING_DENIED", "Invalid or expired setup code.")
		return
	}
	var principal identity.Principal
	hash := pairingHash(input.Code)
	err := repo.DB.QueryRow(r.Context(), `
		UPDATE paired_displays d SET paired_at = now()
		FROM branches b WHERE b.id = d.branch_id AND b.is_active
		AND d.code_hash = $1 AND d.paired_at IS NULL AND d.expires_at > now()
		RETURNING d.id::text, d.branch_id::text
	`, hash).Scan(&principal.Subject, &principal.BranchID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.Error(w, r, 401, "PAIRING_DENIED", "Invalid or expired setup code.")
		return
	}
	if err != nil {
		httpapi.Error(w, r, 503, "PAIRING_UNAVAILABLE", "Display pairing unavailable.")
		return
	}
	principal.ActorType, principal.DeviceType = "DEVICE", identity.TV
	principal.DeviceRevision = h.service.tokens.DeviceRevision(hash)
	token, err := h.service.tokens.Issue(principal, h.service.deviceTTL)
	if err != nil {
		httpapi.Error(w, r, 503, "PAIRING_UNAVAILABLE", "Display pairing unavailable.")
		return
	}
	refresh, expires, err := h.service.issueDeviceRefresh(r.Context(), principal)
	if err != nil {
		httpapi.Error(w, r, 503, "PAIRING_UNAVAILABLE", "Display pairing unavailable.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.Success(w, r, 200, map[string]any{
		"principal":          principal,
		"access_token":       token,
		"refresh_token":      refresh,
		"refresh_expires_in": expires,
		"token_type":         "Bearer",
	})
}
