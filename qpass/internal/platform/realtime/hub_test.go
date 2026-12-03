package realtime

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"qpass/internal/modules/queue/application"
	"qpass/internal/modules/queue/domain"
	"qpass/internal/platform/config"
	"qpass/internal/platform/httpapi"
	"qpass/internal/shared/identity"
)

type stubVerifier struct {
	err error
}

func (s *stubVerifier) VerifyPrincipal(context.Context, identity.Principal) error {
	return s.err
}

func TestTicketStoreSingleUseAndExpiry(t *testing.T) {
	now := time.Now()
	store := NewTicketStore(10*time.Second, 10)
	store.now = func() time.Time { return now }

	p := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Operator, BranchID: uuid.NewString()}
	tok, _, ok := store.Issue(p, p.BranchID)
	if !ok || tok == "" {
		t.Fatal("failed to issue ticket")
	}
	got, ok := store.Consume(tok)
	if !ok || got.Principal.Subject != p.Subject {
		t.Fatal("failed to consume valid ticket")
	}
	if _, ok := store.Consume(tok); ok {
		t.Fatal("reused ticket must be rejected")
	}

	expiredTok, _, ok := store.Issue(p, p.BranchID)
	if !ok {
		t.Fatal("failed to issue second ticket")
	}
	now = now.Add(11 * time.Second)
	if _, ok := store.Consume(expiredTok); ok {
		t.Fatal("expired ticket must be rejected")
	}
}

func TestHubSlowClientAndBranchLimit(t *testing.T) {
	hub := NewHub(1)
	b1 := uuid.NewString()
	c1 := &Client{ID: "1", BranchID: b1, Room: DisplayRoom(b1), Send: make(chan []byte, 1)}
	c2 := &Client{ID: "2", BranchID: b1, Room: DisplayRoom(b1), Send: make(chan []byte, 1)}

	if !hub.Register(c1) {
		t.Fatal("first client should register")
	}
	if hub.Register(c2) {
		t.Fatal("second client exceeds branch limit=1")
	}
	// Fill c1 buffer, then broadcast again to trigger slow client eviction.
	hub.Broadcast(DisplayRoom(b1), []byte("msg1"))
	hub.Broadcast(DisplayRoom(b1), []byte("msg2"))
	if hub.RoomSize(DisplayRoom(b1)) != 0 {
		t.Fatalf("slow client should be evicted, room size=%d", hub.RoomSize(DisplayRoom(b1)))
	}
}

func TestWebSocketEndToEndThroughMiddleware(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := NewHub(10)
	tickets := NewTicketStore(30*time.Second, 100)
	verifier := &stubVerifier{}
	limiter := httpapi.NewRateLimiter(100, time.Minute)

	cfg := config.Config{
		QueryTimeout:              2 * time.Second,
		WSPingInterval:            5 * time.Second,
		WSWriteTimeout:            2 * time.Second,
		WSPingTimeout:             2 * time.Second,
		WSReadLimit:               4096,
		WSSendBuffer:              16,
		WSTicketTTL:               30 * time.Second,
		WSMaxConnectionsPerBranch: 10,
		WSAllowedOrigins:          []string{"http://localhost:3000"},
	}

	h := NewHandler(hub, tickets, verifier, limiter, logger, cfg)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/ws", h.Connect)
	srv := httptest.NewServer(httpapi.Middleware(mux, logger))
	defer srv.Close()
	defer hub.Shutdown(context.Background())

	branchYGN := uuid.NewString()
	branchMDY := uuid.NewString()
	tvYGN := identity.Principal{Subject: "tv-ygn", ActorType: "DEVICE", DeviceType: identity.TV, BranchID: branchYGN, ExpiresAt: time.Now().Add(time.Hour)}
	opMDY := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Operator, BranchID: branchMDY, ExpiresAt: time.Now().Add(time.Hour)}

	tokYGN, _, _ := tickets.Issue(tvYGN, branchYGN)
	tokMDY, _, _ := tickets.Issue(opMDY, branchMDY)
	tokBadOrigin, _, _ := tickets.Issue(tvYGN, branchYGN)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws?ticket="

	// Disallowed origin rejected.
	if _, _, err := websocket.Dial(ctx, wsBase+tokBadOrigin, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://evil.example.com"}},
	}); err == nil {
		t.Fatal("expected origin check to reject disallowed origin")
	}

	// Authorized Yangon TV and Mandalay Operator connect with allowed origin.
	connYGN, _, err := websocket.Dial(ctx, wsBase+tokYGN, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://localhost:3000"}},
	})
	if err != nil {
		t.Fatalf("YGN dial failed: %v", err)
	}
	defer connYGN.CloseNow()

	connMDY, _, err := websocket.Dial(ctx, wsBase+tokMDY, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://localhost:3000"}},
	})
	if err != nil {
		t.Fatalf("MDY dial failed: %v", err)
	}
	defer connMDY.CloseNow()

	// Publish Yangon event.
	pub := Publisher{Hub: hub}
	_ = pub.Publish(ctx, application.QueueNotification{
		EventID:       uuid.NewString(),
		Type:          "queue.ticket.called",
		BranchID:      branchYGN,
		OccurredAt:    time.Now().UTC(),
		DisplayPublic: true,
		Data: application.NotificationData{
			TicketID:     uuid.NewString(),
			TicketNumber: "A001",
			Status:       domain.StatusCalled,
			CounterCode:  "C01",
		},
	})

	_, raw, err := connYGN.Read(ctx)
	if err != nil {
		t.Fatalf("expected YGN message, got err=%v", err)
	}
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != "queue.ticket.called" || msg.BranchID != branchYGN {
		t.Fatalf("unexpected ws message: %s, err=%v", raw, err)
	}

	// Mandalay client must NOT receive Yangon event.
	mdyCtx, mdyCancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer mdyCancel()
	if _, unexpected, err := connMDY.Read(mdyCtx); err == nil {
		t.Fatalf("cross-branch event leaked to MDY: %s", unexpected)
	}
}
