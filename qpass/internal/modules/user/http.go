package user

import (
	"log/slog"
	"net/http"

	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/validation"
	"qpass/internal/shared/identity"
)

func Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler, s Service, v *validation.Validator, logger *slog.Logger, maxBody int64) {
	handle := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, secure("user.manage", fn))
	}

	handle("GET /api/v1/admin/users", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := httpapi.ParsePagination(r)
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Invalid pagination.")
			return
		}
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		rows, total, err := s.List(r.Context(), actor, r.URL.Query().Get("branch_id"), size, (page-1)*size)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		httpapi.Page(w, r, rows, page, size, total)
	})

	handle("POST /api/v1/admin/users", func(w http.ResponseWriter, r *http.Request) {
		var req CreateRequest
		if !httpapi.Decode(w, r, &req, maxBody) {
			return
		}
		if err := v.Validate(req); err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		created, err := s.Create(r.Context(), actor, req)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		logger.Info("user created", "actor_id", actor.Subject, "user_id", created.ID, "role", created.Role, "branch_id", created.BranchID, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusCreated, created)
	})

	handle("GET /api/v1/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "User ID must be a UUID.")
			return
		}
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		u, err := s.Get(r.Context(), actor, id)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		httpapi.Success(w, r, http.StatusOK, u)
	})

	handle("PATCH /api/v1/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "User ID must be a UUID.")
			return
		}
		var req UpdateRequest
		if !httpapi.Decode(w, r, &req, maxBody) {
			return
		}
		if err := v.Validate(req); err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		updated, err := s.Update(r.Context(), actor, id, req)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		logger.Info("user updated", "actor_id", actor.Subject, "user_id", updated.ID, "role", updated.Role, "branch_id", updated.BranchID, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusOK, updated)
	})
}
