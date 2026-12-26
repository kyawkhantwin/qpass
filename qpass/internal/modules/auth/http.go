package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/observability"
	"qpass/internal/platform/security"
	"qpass/internal/shared/identity"
)

type HTTP struct {
	service          *Service
	logger           *slog.Logger
	timeout          time.Duration
	maxBody          int64
	limits           *limiter
	rateLimitEnabled bool
}

func Register(mux *http.ServeMux, service *Service, logger *slog.Logger, timeout time.Duration, maxBody int64, rateLimitEnabled bool) HTTP {
	h := HTTP{service, logger, timeout, maxBody, &limiter{entries: make(map[string]limitEntry)}, rateLimitEnabled}
	mux.HandleFunc("POST /api/v1/auth/login", h.login(false))
	mux.HandleFunc("POST /api/v1/auth/refresh", h.refresh(false))
	mux.HandleFunc("POST /api/v1/auth/revoke-refresh", h.refresh(true))
	mux.HandleFunc("POST /api/v1/auth/device/login", h.login(true))
	mux.HandleFunc("POST /api/v1/auth/device/refresh", h.refreshDevice)
	mux.HandleFunc("POST /api/v1/auth/display/pair", h.redeemDisplayCode)
	mux.Handle("POST /api/v1/admin/displays/pairing", h.protect(true, h.createDisplayCode))
	mux.Handle("GET /api/v1/auth/me", h.protect(false, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		httpapi.Success(w, r, 200, p)
	}))
	mux.Handle("POST /api/v1/auth/logout-all", h.protect(true, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		h.mutation(w, r, h.service.LogoutAll(r.Context(), p))
	}))
	mux.Handle("POST /api/v1/auth/change-password", h.protect(true, h.changePassword))
	return h
}

func (h HTTP) Require(permission string, handler http.HandlerFunc) http.Handler {
	return h.protect(false, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !p.Allows(permission) {
			observability.Log(r.Context(), h.logger, slog.LevelWarn, "security.permission.denied", "Required permission was denied",
				slog.String("permission", permission), slog.String("outcome", "DENIED"), slog.String("route", r.Pattern))
			httpapi.Error(w, r, 403, "FORBIDDEN", "Insufficient permissions.")
			return
		}
		handler(w, r)
	})
}

type userLogin struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type deviceLogin struct {
	ID     string `json:"device_id"`
	Secret string `json:"secret"`
}

func (h HTTP) login(device bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		kind, perMinute := "user", 5
		if device {
			kind, perMinute = "device", 10
		}
		if !h.allow(w, r, kind+":ip:"+host, perMinute) {
			return
		}
		var name, secret string
		if device {
			var input deviceLogin
			if !httpapi.Decode(w, r, &input, h.maxBody) {
				return
			}
			name, secret = input.ID, input.Secret
		} else {
			var input userLogin
			if !httpapi.Decode(w, r, &input, h.maxBody) {
				return
			}
			name, secret = strings.ToLower(strings.TrimSpace(input.Username)), input.Password
		}
		if len(name) == 0 || len(name) > 128 || len(secret) == 0 || len(secret) > 512 {
			httpapi.Error(w, r, 422, "VALIDATION_ERROR", "Provide valid credentials.")
			return
		}
		if !h.allow(w, r, kind+":account:"+name, perMinute) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
		defer cancel()
		login := h.service.Login
		if device {
			login = h.service.DeviceLogin
		}
		p, token, err := login(ctx, name, secret)
		if err != nil {
			h.failure(w, r, err)
			return
		}
		httpapi.ObservePrincipal(w, p)
		observability.Log(identity.WithPrincipal(r.Context(), p), h.logger, slog.LevelInfo,
			"security.authentication.succeeded", "Authentication succeeded", slog.String("outcome", "SUCCESS"))
		result := map[string]any{"access_token": token, "token_type": "Bearer", "principal": p}
		if !device {
			refresh, err := h.service.issueRefresh(ctx, p)
			if err != nil {
				h.failure(w, r, err)
				return
			}
			result["refresh_token"] = refresh
		} else if p.DeviceType == identity.TV {
			refresh, expires, err := h.service.issueDeviceRefresh(ctx, p)
			if err != nil {
				h.failure(w, r, err)
				return
			}
			result["refresh_token"] = refresh
			result["refresh_expires_in"] = expires
		}
		w.Header().Set("Cache-Control", "no-store")
		httpapi.Success(w, r, 200, result)
	}
}

func (h HTTP) protect(userOnly bool, next func(http.ResponseWriter, *http.Request, identity.Principal)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, value, found := strings.Cut(r.Header.Get("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || len(value) == 0 || len(value) > 4096 {
			h.failure(w, r, ErrUnauthorized)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
		defer cancel()
		p, err := h.service.Authenticate(ctx, value)
		if err != nil {
			h.failure(w, r, err)
			return
		}
		httpapi.ObservePrincipal(w, p)
		if userOnly && p.ActorType != "USER" {
			httpapi.Error(w, r, 403, "FORBIDDEN", "This operation requires a staff account.")
			return
		}
		if h.rateLimitEnabled && !h.limits.allow("actor:"+p.ActorType+":"+p.Subject, 1200, 40, time.Now()) {
			rateLimited(w, r, "1")
			return
		}
		next(w, r.WithContext(identity.WithPrincipal(ctx, p)), p)
	})
}

func (h HTTP) changePassword(w http.ResponseWriter, r *http.Request, p identity.Principal) {
	var input struct {
		Old string `json:"current_password"`
		New string `json:"new_password"`
	}
	if !httpapi.Decode(w, r, &input, h.maxBody) {
		return
	}
	if len(input.Old) == 0 || len(input.Old) > 512 || !security.ValidPassword(input.New) {
		httpapi.Error(w, r, 422, "VALIDATION_ERROR", "New password must contain 12 to 128 characters.")
		return
	}
	h.mutation(w, r, h.service.ChangePassword(r.Context(), p, input.Old, input.New))
}

func (h HTTP) mutation(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.failure(w, r, err)
		return
	}
	httpapi.Success(w, r, 200, map[string]bool{"revoked": true})
}

func (h HTTP) failure(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, jwt.ErrTokenExpired):
		httpapi.Error(w, r, 401, "TOKEN_EXPIRED", "Access token expired.")
	case errors.Is(err, ErrUnauthorized):
		httpapi.Error(w, r, 401, "UNAUTHORIZED", "Authentication required.")
	case errors.Is(err, ErrCredentials):
		httpapi.Error(w, r, 401, "INVALID_CREDENTIALS", "Invalid credentials.")
	case errors.Is(err, context.DeadlineExceeded):
		httpapi.Error(w, r, 503, "SERVICE_UNAVAILABLE", "Authentication is temporarily unavailable.")
	default:
		httpapi.WriteAppError(w, r, h.logger, err)
	}
}

type limitEntry struct {
	tokens float64
	last   time.Time
}
type limiter struct {
	mu      sync.Mutex
	entries map[string]limitEntry
	swept   time.Time
}

func (h HTTP) allow(w http.ResponseWriter, r *http.Request, key string, perMinute int) bool {
	if !h.rateLimitEnabled || h.limits.allow(key, perMinute, perMinute, time.Now()) {
		return true
	}
	rateLimited(w, r, "60")
	return false
}

func rateLimited(w http.ResponseWriter, r *http.Request, retryAfter string) {
	w.Header().Set("Retry-After", retryAfter)
	httpapi.Error(w, r, 429, "RATE_LIMIT_EXCEEDED", "Too many requests.")
}

func (l *limiter) allow(key string, perMinute, burst int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) >= time.Minute {
		for key, entry := range l.entries {
			if now.Sub(entry.last) >= 10*time.Minute {
				delete(l.entries, key)
			}
		}
		l.swept = now
	}
	entry, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= 10000 {
			return false
		}
		entry.tokens = float64(burst)
	} else {
		entry.tokens = min(float64(burst), entry.tokens+max(0, now.Sub(entry.last).Seconds())*float64(perMinute)/60)
	}
	entry.last = now
	allowed := entry.tokens >= 1
	if allowed {
		entry.tokens--
	}
	l.entries[key] = entry
	return allowed
}
