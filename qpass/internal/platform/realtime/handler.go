package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
	"qpass/internal/platform/config"
	"qpass/internal/platform/httpapi"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type PrincipalVerifier interface {
	VerifyPrincipal(ctx context.Context, principal identity.Principal) error
}

type Handler struct {
	hub      *Hub
	tickets  *TicketStore
	verifier PrincipalVerifier
	limiter  *httpapi.RateLimiter
	logger   *slog.Logger
	cfg      config.Config
}

func NewHandler(hub *Hub, tickets *TicketStore, verifier PrincipalVerifier, limiter *httpapi.RateLimiter, logger *slog.Logger, cfg config.Config) *Handler {
	return &Handler{
		hub:      hub,
		tickets:  tickets,
		verifier: verifier,
		limiter:  limiter,
		logger:   logger,
		cfg:      cfg,
	}
}

func (h *Handler) Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler) {
	ticketLimit := func(next http.HandlerFunc) http.Handler {
		return httpapi.LimitHandler(h.limiter, "ws-ticket", rate.Limit(10.0/60.0), 10, 60, func(r *http.Request) string {
			if p, ok := identity.FromContext(r.Context()); ok {
				return p.ActorType + ":" + p.Subject
			}
			return r.RemoteAddr
		}, next)
	}
	wsLimit := func(next http.HandlerFunc) http.Handler {
		return httpapi.LimitHandler(h.limiter, "ws-handshake", rate.Limit(10.0/60.0), 10, 60, func(r *http.Request) string {
			proxies, _ := h.cfg.ParsedTrustedProxies()
			return httpapi.ClientIP(r, proxies)
		}, next)
	}

	mux.Handle("POST /api/v1/realtime/ticket", secure("realtime.connect", ticketLimit(h.IssueTicket).ServeHTTP))
	mux.Handle("GET /api/v1/ws", wsLimit(h.Connect))
}

func (h *Handler) IssueTicket(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.FromContext(r.Context())
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
		return
	}
	requestedBranch := r.URL.Query().Get("branch_id")
	if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
		var body struct {
			BranchID string `json:"branch_id"`
		}
		if r.Header.Get("Content-Type") != "" {
			if !httpapi.Decode(w, r, &body, h.cfg.MaxBodyBytes) {
				return
			}
			if body.BranchID != "" {
				requestedBranch = body.BranchID
			}
		} else {
			buf := make([]byte, 1)
			if n, err := r.Body.Read(buf); n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
				httpapi.Error(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Send an application/json request.")
				return
			}
		}
	}
	branchID, err := actor.ResolveBranch(strings.TrimSpace(requestedBranch))
	if err != nil {
		if err == identity.ErrBranchAccess {
			httpapi.WriteAppError(w, r, h.logger, apperror.BranchDenied("Branch access denied."))
			return
		}
		httpapi.WriteAppError(w, r, h.logger, apperror.Validation("A valid branch_id is required."))
		return
	}

	token, expiresIn, ok := h.tickets.Issue(actor, branchID)
	if !ok {
		httpapi.Error(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Real-time ticket capacity reached.")
		return
	}
	httpapi.Success(w, r, http.StatusOK, map[string]any{
		"ticket":     token,
		"expires_in": expiresIn,
	})
}

func (h *Handler) Connect(w http.ResponseWriter, r *http.Request) {
	rawTicket := r.URL.Query().Get("ticket")
	ticket, ok := h.tickets.Consume(rawTicket)
	if !ok {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired WebSocket connection ticket.")
		return
	}

	verifyCtx, cancel := context.WithTimeout(r.Context(), h.cfg.QueryTimeout)
	err := h.verifier.VerifyPrincipal(verifyCtx, ticket.Principal)
	cancel()
	if err != nil {
		httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Actor is no longer authorized.")
		return
	}

	room := OperationsRoom(ticket.BranchID)
	if ticket.Principal.ActorType == "DEVICE" && ticket.Principal.DeviceType == identity.TV {
		room = DisplayRoom(ticket.BranchID)
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns:  h.cfg.WSAllowedOrigins,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		h.logger.Warn("websocket upgrade rejected", "branch_id", ticket.BranchID, "request_id", httpapi.RequestID(r.Context()), "error", err)
		return
	}
	conn.SetReadLimit(h.cfg.WSReadLimit)

	connCtx, connCancel := context.WithCancel(context.Background())
	client := &Client{
		ID:        uuid.NewString(),
		ActorID:   ticket.Principal.Subject,
		BranchID:  ticket.BranchID,
		Room:      room,
		Principal: ticket.Principal,
		Send:      make(chan []byte, h.cfg.WSSendBuffer),
		Conn:      conn,
		cancel:    connCancel,
		onSlow: func() {
			h.logger.Warn("websocket send buffer full", "branch_id", ticket.BranchID, "room", room, "buffer_capacity", h.cfg.WSSendBuffer)
		},
	}

	if !h.hub.Register(client) {
		connCancel()
		_ = conn.Close(websocket.StatusTryAgainLater, "branch connection limit reached or shutting down")
		return
	}

	connectedAt := time.Now()
	h.logger.Info("websocket connected", "connection_id", client.ID, "actor_id", client.ActorID, "branch_id", client.BranchID, "room", client.Room)

	if !h.hub.Track(func() {
		defer func() {
			connCancel()
			h.hub.Unregister(client)
			_ = conn.CloseNow()
			h.logger.Info("websocket disconnected", "connection_id", client.ID, "branch_id", client.BranchID, "duration_ms", time.Since(connectedAt).Milliseconds())
		}()
		h.serveConnection(connCtx, connCancel, client)
	}) {
		connCancel()
		h.hub.Unregister(client)
		_ = conn.CloseNow()
	}
}

func (h *Handler) serveConnection(ctx context.Context, cancel context.CancelFunc, client *Client) {
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		defer cancel()
		for {
			_, _, err := client.Conn.Read(ctx)
			if err != nil {
				return
			}
		}
	}()
	defer func() {
		cancel()
		_ = client.Conn.CloseNow()
		<-readDone
	}()

	pingTicker := time.NewTicker(h.cfg.WSPingInterval)
	defer pingTicker.Stop()

	heartbeat, _ := json.Marshal(struct {
		Type      string `json:"type"`
		TimeoutMS int64  `json:"timeout_ms"`
	}{"heartbeat", (3*h.cfg.WSPingInterval + h.cfg.WSPingTimeout).Milliseconds()})

	revalidateTicker := time.NewTicker(30 * time.Second)
	defer revalidateTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-readDone:
			return
		case msg, ok := <-client.Send:
			if !ok {
				return
			}
			writeCtx, wCancel := context.WithTimeout(ctx, h.cfg.WSWriteTimeout)
			err := client.Conn.Write(writeCtx, websocket.MessageText, msg)
			wCancel()
			if err != nil {
				h.logger.Debug("websocket write failed", "connection_id", client.ID, "branch_id", client.BranchID, "error", err)
				return
			}
		case <-pingTicker.C:
			pingCtx, pCancel := context.WithTimeout(ctx, h.cfg.WSPingTimeout)
			err := client.Conn.Ping(pingCtx)
			pCancel()
			if err != nil {
				h.logger.Debug("websocket ping failed", "connection_id", client.ID, "branch_id", client.BranchID, "error", err)
				_ = client.Conn.Close(websocket.StatusGoingAway, "ping timeout")
				return
			}
			if client.Room == DisplayRoom(client.BranchID) {
				writeCtx, wCancel := context.WithTimeout(ctx, h.cfg.WSWriteTimeout)
				err := client.Conn.Write(writeCtx, websocket.MessageText, heartbeat)
				wCancel()
				if err != nil {
					return
				}
			}
		case <-revalidateTicker.C:
			vCtx, vCancel := context.WithTimeout(ctx, h.cfg.QueryTimeout)
			err := h.verifier.VerifyPrincipal(vCtx, client.Principal)
			vCancel()
			if err != nil {
				_ = client.Conn.Close(websocket.StatusPolicyViolation, "session expired or revoked")
				return
			}
		}
	}
}
