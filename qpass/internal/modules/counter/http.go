package counter

import (
	"context"
	"log/slog"
	"net/http"

	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/validation"
	"qpass/internal/shared/identity"
)

func Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler, s Service, v *validation.Validator, logger *slog.Logger, maxBody int64) {
	admin := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, secure("counter.manage", fn))
	}
	operator := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, secure("counter.operate", fn))
	}

	admin("GET /api/v1/admin/counters", func(w http.ResponseWriter, r *http.Request) {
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

	admin("POST /api/v1/admin/counters", func(w http.ResponseWriter, r *http.Request) {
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
		logger.Info("counter created", "actor_id", actor.Subject, "counter_id", created.ID, "branch_id", created.BranchID, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusCreated, created)
	})

	admin("GET /api/v1/admin/counters/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Counter ID must be a UUID.")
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
	})

	admin("PATCH /api/v1/admin/counters/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Counter ID must be a UUID.")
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
		logger.Info("counter updated", "actor_id", actor.Subject, "counter_id", updated.ID, "branch_id", updated.BranchID, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusOK, updated)
	})

	admin("PUT /api/v1/admin/counters/{id}/services", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Counter ID must be a UUID.")
			return
		}
		var req SetServicesRequest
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
		updated, err := s.SetServices(r.Context(), actor, r.URL.Query().Get("branch_id"), id, req)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		logger.Info("counter services updated", "actor_id", actor.Subject, "counter_id", updated.ID, "branch_id", updated.BranchID, "service_count", len(updated.ServiceIDs), "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusOK, updated)
	})

	admin("PUT /api/v1/admin/counters/{id}/operator", func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Counter ID must be a UUID.")
			return
		}
		var req SetOperatorRequest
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
		updated, err := s.SetOperator(r.Context(), actor, r.URL.Query().Get("branch_id"), id, req)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		logger.Info("counter operator updated", "actor_id", actor.Subject, "counter_id", updated.ID, "branch_id", updated.BranchID, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusOK, updated)
	})

	operator("GET /api/v1/counter/me", func(w http.ResponseWriter, r *http.Request) {
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		c, err := s.MyCounter(r.Context(), actor)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		httpapi.Success(w, r, http.StatusOK, c)
	})

	operator("POST /api/v1/counter/open", lifecycleHandler("open", s.Open, logger))
	operator("POST /api/v1/counter/close", lifecycleHandler("close", s.Close, logger))
	operator("POST /api/v1/counter/pause", lifecycleHandler("pause", s.Pause, logger))
	operator("POST /api/v1/counter/resume", lifecycleHandler("resume", s.Resume, logger))
}

func lifecycleHandler(action string, op func(context.Context, identity.Principal) (Counter, error), logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		updated, err := op(r.Context(), actor)
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		logger.Info("counter status changed", "action", action, "actor_id", actor.Subject, "counter_id", updated.ID, "branch_id", updated.BranchID, "status", updated.Status, "request_id", httpapi.RequestID(r.Context()))
		httpapi.Success(w, r, http.StatusOK, updated)
	}
}
