package service

import (
	"log/slog"
	"net/http"

	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/validation"
	"qpass/internal/shared/identity"
)

func Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler, s Service, v *validation.Validator, logger *slog.Logger, maxBody int64) {
	mux.Handle("GET /api/v1/admin/services", secure("service.manage", func(w http.ResponseWriter, r *http.Request) {
		listServices(w, r, s, logger, false)
	}))

	mux.Handle("GET /api/v1/kiosk/services", secure("service.read", func(w http.ResponseWriter, r *http.Request) {
		listServices(w, r, s, logger, true)
	}))

	mux.Handle("POST /api/v1/admin/services", secure("service.manage", func(w http.ResponseWriter, r *http.Request) {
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
		logger.Info("service created", "actor_id", actor.Subject, "service_id", created.ID, "branch_id", created.BranchID, "prefix", created.Prefix, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusCreated, created)
	}))

	mux.Handle("GET /api/v1/admin/services/{id}", secure("service.manage", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Service ID must be a UUID.")
			return
		}
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		item, err := s.Get(r.Context(), actor, r.URL.Query().Get("branch_id"), id)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		httpapi.Success(w, r, http.StatusOK, item)
	}))

	mux.Handle("PATCH /api/v1/admin/services/{id}", secure("service.manage", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Service ID must be a UUID.")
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
		updated, err := s.Update(r.Context(), actor, r.URL.Query().Get("branch_id"), id, req)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		logger.Info("service updated", "actor_id", actor.Subject, "service_id", updated.ID, "branch_id", updated.BranchID, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusOK, updated)
	}))
}

func listServices(w http.ResponseWriter, r *http.Request, s Service, logger *slog.Logger, activeOnly bool) {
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
	rows, total, err := s.List(r.Context(), actor, r.URL.Query().Get("branch_id"), activeOnly, size, (page-1)*size)
	if err != nil {
		httpapi.WriteAppError(w, r, logger, err)
		return
	}
	httpapi.Page(w, r, rows, page, size, total)
}
