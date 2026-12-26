package queuehttp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/time/rate"
	"qpass/internal/modules/queue/application"
	"qpass/internal/modules/queue/domain"
	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/validation"
	"qpass/internal/shared/identity"
)

type Handler struct {
	service   application.Service
	validator *validation.Validator
	logger    *slog.Logger
	limiter   *httpapi.RateLimiter
	maxBody   int64
}

func NewHandler(svc application.Service, v *validation.Validator, logger *slog.Logger, limiter *httpapi.RateLimiter, maxBody int64) *Handler {
	return &Handler{
		service:   svc,
		validator: v,
		logger:    logger,
		limiter:   limiter,
		maxBody:   maxBody,
	}
}

func (h *Handler) Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler) {
	kioskLimit := func(next http.HandlerFunc) http.Handler {
		return httpapi.LimitHandler(h.limiter, "kiosk-ticket", rate.Limit(10), 20, 1, func(r *http.Request) string {
			if p, ok := identity.FromContext(r.Context()); ok {
				return p.ActorType + ":" + p.Subject
			}
			return r.RemoteAddr
		}, next)
	}
	operatorLimit := func(next http.HandlerFunc) http.Handler {
		return httpapi.LimitHandler(h.limiter, "counter-op", rate.Limit(5), 10, 1, func(r *http.Request) string {
			if p, ok := identity.FromContext(r.Context()); ok {
				return p.Subject
			}
			return r.RemoteAddr
		}, next)
	}

	// Kiosk routes
	mux.Handle("POST /api/v1/kiosk/tickets", secure("ticket.create", kioskLimit(h.GenerateTicket).ServeHTTP))
	mux.Handle("GET /api/v1/kiosk/tickets/{id}", secure("service.read", h.GetKioskTicket))

	// Counter / operator queue routes
	mux.Handle("GET /api/v1/counter/queue", secure("ticket.operate", h.CounterQueue))
	mux.Handle("GET /api/v1/counter/current-ticket", secure("ticket.operate", h.CounterCurrentTicket))
	mux.Handle("POST /api/v1/counter/call-next", secure("ticket.operate", operatorLimit(h.CallNext).ServeHTTP))
	mux.Handle("POST /api/v1/counter/tickets/{id}/recall", secure("ticket.operate", operatorLimit(h.ticketOp(h.service.Recall)).ServeHTTP))
	mux.Handle("POST /api/v1/counter/tickets/{id}/start", secure("ticket.operate", operatorLimit(h.ticketOp(h.service.Start)).ServeHTTP))
	mux.Handle("POST /api/v1/counter/tickets/{id}/complete", secure("ticket.operate", operatorLimit(h.ticketOp(h.service.Complete)).ServeHTTP))
	mux.Handle("POST /api/v1/counter/tickets/{id}/skip", secure("ticket.operate", operatorLimit(h.ticketOp(h.service.Skip)).ServeHTTP))
	mux.Handle("POST /api/v1/counter/tickets/{id}/requeue", secure("ticket.operate", operatorLimit(h.ticketOp(h.service.Requeue)).ServeHTTP))
	mux.Handle("POST /api/v1/counter/tickets/{id}/transfer", secure("ticket.operate", operatorLimit(h.Transfer).ServeHTTP))

	// Admin ticket routes
	mux.Handle("POST /api/v1/admin/services/{id}/reset-sequence", secure("service.manage", h.ResetServiceSequence))
	mux.Handle("GET /api/v1/admin/tickets", secure("ticket.read", h.ListTickets))
	mux.Handle("GET /api/v1/admin/tickets/{id}/events", secure("ticket.read", h.ListTicketEvents))
	mux.Handle("POST /api/v1/admin/tickets/{id}/cancel", secure("ticket.cancel", h.Cancel))

	// Public display state (authenticated TV / staff)
	mux.Handle("GET /api/v1/display/state", secure("display.read", h.DisplayState))
	mux.Handle("GET /api/v1/display/active", secure("display.read", h.displaySnapshot(application.DisplayActive)))
	mux.Handle("GET /api/v1/display/waiting", secure("display.read", h.displaySnapshot(application.DisplayWaiting)))
}

func (h *Handler) ResetServiceSequence(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	batch, err := h.service.ResetServiceSequence(r.Context(), actor, r.URL.Query().Get("branch_id"), r.PathValue("id"))
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Success(w, r, http.StatusOK, map[string]int{"sequence_batch": batch})
}

func (h *Handler) GenerateTicket(w http.ResponseWriter, r *http.Request) {
	var req GenerateTicketRequest
	if !httpapi.Decode(w, r, &req, h.maxBody) {
		return
	}
	if err := h.validator.Validate(req); err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	res, err := h.service.GenerateTicket(r.Context(), actor, req.BranchID, req.ServiceID, req.RequestID, req.Priority)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	httpapi.Success(w, r, status, res.Ticket)
}

func (h *Handler) GetKioskTicket(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.ParseUUIDParam(r, "id")
	if !ok {
		httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ticket ID must be a UUID.")
		return
	}
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	ticket, err := h.service.GetKioskTicket(r.Context(), actor, r.URL.Query().Get("branch_id"), id)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Success(w, r, http.StatusOK, ticket)
}

func (h *Handler) CallNext(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeOptionalAction(w, r)
	if !ok {
		return
	}
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	res, err := h.service.CallNext(r.Context(), actor, req.RequestID)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Success(w, r, http.StatusOK, res)
}

func (h *Handler) ticketOp(fn func(context.Context, identity.Principal, string, string) (domain.Ticket, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.ParseUUIDParam(r, "id")
		if !ok {
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ticket ID must be a UUID.")
			return
		}
		req, ok := h.decodeOptionalAction(w, r)
		if !ok {
			return
		}
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		ticket, err := fn(r.Context(), actor, id, req.RequestID)
		if err != nil {
			httpapi.WriteAppError(w, r, h.logger, err)
			return
		}
		httpapi.Success(w, r, http.StatusOK, ticket)
	}
}

func (h *Handler) Transfer(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.ParseUUIDParam(r, "id")
	if !ok {
		httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ticket ID must be a UUID.")
		return
	}
	var req TransferRequest
	if !httpapi.Decode(w, r, &req, h.maxBody) {
		return
	}
	if err := h.validator.Validate(req); err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	ticket, err := h.service.Transfer(r.Context(), actor, id, req.TargetServiceID, req.Reason, req.RequestID)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Success(w, r, http.StatusOK, ticket)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.ParseUUIDParam(r, "id")
	if !ok {
		httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ticket ID must be a UUID.")
		return
	}
	var req CancelRequest
	if r.ContentLength != 0 && r.Body != http.NoBody {
		if !httpapi.Decode(w, r, &req, h.maxBody) {
			return
		}
		if err := h.validator.Validate(req); err != nil {
			httpapi.WriteAppError(w, r, h.logger, err)
			return
		}
	}
	branchID := r.URL.Query().Get("branch_id")
	if req.BranchID != "" {
		branchID = req.BranchID
	}
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	ticket, err := h.service.Cancel(r.Context(), actor, branchID, id, req.Reason, req.RequestID)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Success(w, r, http.StatusOK, ticket)
}

func (h *Handler) CounterQueue(w http.ResponseWriter, r *http.Request) {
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
	query := r.URL.Query()
	rows, total, err := h.service.CounterQueue(r.Context(), actor, query.Get("status"), query.Get("ticket_number"), size, (page-1)*size)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Page(w, r, rows, page, size, total)
}

func (h *Handler) CounterCurrentTicket(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	ticket, err := h.service.CounterCurrentTicket(r.Context(), actor)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Success(w, r, http.StatusOK, map[string]any{"ticket": ticket})
}

func (h *Handler) ListTickets(w http.ResponseWriter, r *http.Request) {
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
	q := r.URL.Query()
	rows, total, err := h.service.ListTickets(
		r.Context(), actor,
		q.Get("branch_id"), q.Get("service_id"), q.Get("status"), q.Get("business_date"),
		size, (page-1)*size,
	)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Page(w, r, rows, page, size, total)
}

func (h *Handler) ListTicketEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.ParseUUIDParam(r, "id")
	if !ok {
		httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ticket ID must be a UUID.")
		return
	}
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
	rows, total, err := h.service.ListTicketEvents(r.Context(), actor, r.URL.Query().Get("branch_id"), id, size, (page-1)*size)
	if err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return
	}
	httpapi.Page(w, r, rows, page, size, total)
}

func (h *Handler) DisplayState(w http.ResponseWriter, r *http.Request) {
	h.displaySnapshot(application.DisplayAll)(w, r)
}

type displayActiveTicket struct {
	ID          string              `json:"id"`
	Number      string              `json:"ticket_number"`
	Status      domain.TicketStatus `json:"status"`
	CounterCode string              `json:"counter_code,omitempty"`
	CounterName string              `json:"counter_name,omitempty"`
	CalledAt    *time.Time          `json:"called_at,omitempty"`
	StartedAt   *time.Time          `json:"started_at,omitempty"`
}

func (h *Handler) displaySnapshot(view application.DisplayView) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		waitingLimit := 200
		if raw := r.URL.Query().Get("waiting_limit"); raw != "" {
			limit, err := strconv.Atoi(raw)
			if err != nil || limit < 0 || limit > 200 {
				httpapi.Error(w, r, http.StatusUnprocessableEntity, "INVALID_QUERY", "waiting_limit must be between 0 and 200.")
				return
			}
			waitingLimit = limit
		}
		state, err := h.service.DisplaySnapshot(r.Context(), actor, r.URL.Query().Get("branch_id"), waitingLimit, view)
		if err != nil {
			httpapi.WriteAppError(w, r, h.logger, err)
			return
		}
		switch view {
		case application.DisplayActive:
			active := make([]displayActiveTicket, 0, len(state.ActiveCalls))
			calling := 0
			for _, t := range state.ActiveCalls {
				active = append(active, displayActiveTicket{ID: t.ID, Number: t.TicketNumber, Status: t.Status, CounterCode: t.CounterCode, CounterName: t.CounterName, CalledAt: t.CalledAt, StartedAt: t.StartedAt})
				if t.Status == "CALLED" {
					calling++
				}
			}
			httpapi.Success(w, r, http.StatusOK, map[string]any{
				"branch": state.Branch, "branch_revision": state.BranchRevision, "business_date": state.BusinessDate, "generated_at": state.GeneratedAt,
				"active_calls": active, "total_calling": calling, "total_serving": len(active) - calling, "total_active": len(active),
			})
		case application.DisplayWaiting:
			httpapi.Success(w, r, http.StatusOK, map[string]any{
				"branch": state.Branch, "branch_revision": state.BranchRevision, "business_date": state.BusinessDate, "generated_at": state.GeneratedAt,
				"waiting_tickets": state.WaitingTickets, "waiting_counts": state.WaitingCounts, "total_waiting": state.TotalWaiting,
			})
		default:
			httpapi.Success(w, r, http.StatusOK, state)
		}
	}
}

func (h *Handler) decodeOptionalAction(w http.ResponseWriter, r *http.Request) (ActionRequest, bool) {
	var req ActionRequest
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return req, true
	}
	// Peek/allow empty body even without Content-Length when client sends POST with no body.
	if r.Header.Get("Content-Type") == "" {
		buf := make([]byte, 1)
		n, err := r.Body.Read(buf)
		if n == 0 && errors.Is(err, io.EOF) {
			return req, true
		}
	}
	if !httpapi.Decode(w, r, &req, h.maxBody) {
		return ActionRequest{}, false
	}
	if err := h.validator.Validate(req); err != nil {
		httpapi.WriteAppError(w, r, h.logger, err)
		return ActionRequest{}, false
	}
	return req, true
}
