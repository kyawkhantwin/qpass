package branch

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"qpass/internal/platform/httpapi"
	"qpass/internal/shared/identity"
)

func Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler, s Service, logger *slog.Logger, maxBody int64) {
	reply := func(w http.ResponseWriter, r *http.Request, status int, b Branch, err error) {
		switch {
		case err == nil:
			if r.Method != "GET" {
				p, _ := identity.FromContext(r.Context())
				logger.Info("branch changed", "actor_id", p.Subject, "branch_id", b.ID, "request_id", httpapi.RequestID(r.Context()), "route", r.Pattern)
			}
			httpapi.Success(w, r, status, b)
		case errors.Is(err, ErrInvalid):
			httpapi.Error(w, r, 422, "VALIDATION_ERROR", "Provide a valid branch code, name and IANA timezone.")
		case errors.Is(err, ErrNotFound):
			httpapi.Error(w, r, 404, "RESOURCE_NOT_FOUND", "Branch not found.")
		case errors.Is(err, ErrDuplicate):
			httpapi.Error(w, r, 409, "DUPLICATE_RESOURCE", "Branch code already exists.")
		case errors.Is(err, ErrActiveOperations):
			httpapi.Error(w, r, 409, "BRANCH_HAS_ACTIVE_OPERATIONS", "Resolve open tickets and counters before deactivation.")
		default:
			logger.Error("branch operation failed", "request_id", httpapi.RequestID(r.Context()))
			httpapi.Error(w, r, 500, "INTERNAL_SERVER_ERROR", "Internal server error.")
		}
	}
	handle := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, secure("branch.manage", fn))
	}
	handle("GET /api/v1/admin/branches", func(w http.ResponseWriter, r *http.Request) {
		page, ok := number(r.URL.Query().Get("page"), 1, 1000000)
		size, valid := number(r.URL.Query().Get("page_size"), 20, 100)
		if !ok || !valid {
			httpapi.Error(w, r, 422, "VALIDATION_ERROR", "Invalid pagination.")
			return
		}
		rows, total, err := s.Repo.List(r.Context(), size, (page-1)*size)
		if err != nil {
			reply(w, r, 0, Branch{}, err)
			return
		}
		httpapi.Page(w, r, rows, page, size, total)
	})
	handle("POST /api/v1/admin/branches", func(w http.ResponseWriter, r *http.Request) {
		var input Change
		if !httpapi.Decode(w, r, &input, maxBody) {
			return
		}
		b, err := s.Create(r.Context(), input)
		reply(w, r, 201, b, err)
	})
	handle("GET /api/v1/admin/branches/{id}", withID(func(w http.ResponseWriter, r *http.Request, id string) {
		b, err := s.Repo.Get(r.Context(), id)
		reply(w, r, 200, b, err)
	}))
	handle("PATCH /api/v1/admin/branches/{id}", withID(func(w http.ResponseWriter, r *http.Request, id string) {
		var input Change
		if !httpapi.Decode(w, r, &input, maxBody) {
			return
		}
		b, err := s.Update(r.Context(), id, input)
		reply(w, r, 200, b, err)
	}))
	handle("PATCH /api/v1/admin/branches/{id}/status", withID(func(w http.ResponseWriter, r *http.Request, id string) {
		var input struct {
			Active *bool `json:"is_active"`
		}
		if !httpapi.Decode(w, r, &input, maxBody) {
			return
		}
		if input.Active == nil {
			httpapi.Error(w, r, 422, "VALIDATION_ERROR", "is_active is required.")
			return
		}
		b, err := s.SetStatus(r.Context(), id, *input.Active)
		reply(w, r, 200, b, err)
	}))
}

func withID(fn func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil || id == uuid.Nil || len(r.PathValue("id")) != 36 {
			httpapi.Error(w, r, 422, "VALIDATION_ERROR", "Branch ID must be a UUID.")
			return
		}
		fn(w, r, id.String())
	}
}

func number(value string, fallback, max int) (int, bool) {
	if value == "" {
		return fallback, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 1 && n <= max
}
