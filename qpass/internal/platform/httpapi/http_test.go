package httpapi

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/time/rate"
)

func TestDecodeAndMiddleware(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /test", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !Decode(w, r, &body, 32) {
			return
		}
		Success(w, r, http.StatusOK, body)
	})
	mux.HandleFunc("GET /panic", func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})

	handler := Middleware(mux, logger)

	t.Run("rejects unknown fields", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"name":"ok","extra":1}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", w.Code)
		}
	})

	t.Run("rejects oversized body", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"name":"`+strings.Repeat("a", 64)+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("got %d, want 413", w.Code)
		}
	})

	t.Run("rejects wrong media type", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"name":"ok"}`))
		r.Header.Set("Content-Type", "text/plain")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("got %d, want 415", w.Code)
		}
	})

	t.Run("recovers panic and sets security headers", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/panic", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("got %d, want 500", w.Code)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Request-ID") == "" {
			t.Fatal("missing security or request ID headers")
		}
	})

	t.Run("preserves websocket Hijacker through middleware", func(t *testing.T) {
		wsMux := http.NewServeMux()
		wsMux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Errorf("accept failed: %v", err)
				return
			}
			defer c.CloseNow()
			_ = c.Write(r.Context(), websocket.MessageText, []byte("hello"))
			_ = c.Close(websocket.StatusNormalClosure, "")
		})
		srv := httptest.NewServer(Middleware(wsMux, logger))
		defer srv.Close()

		ctx, cancel := httptest.NewRequest(http.MethodGet, "/", nil).Context(), func() {}
		_ = cancel
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
		conn, _, err := websocket.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("dial through middleware failed: %v", err)
		}
		defer conn.CloseNow()
		_, msg, err := conn.Read(ctx)
		if err != nil || !bytes.Equal(msg, []byte("hello")) {
			t.Fatalf("unexpected ws message: %q, err=%v", msg, err)
		}
	})
}

func TestRateLimiterAndClientIP(t *testing.T) {
	rl := NewRateLimiter(10, time.Minute)
	if !rl.Allow("k1", rate.Limit(1), 1) {
		t.Fatal("first request should pass")
	}
	if rl.Allow("k1", rate.Limit(1), 1) {
		t.Fatal("second immediate request should be rate limited")
	}

	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	untrustedReq := httptest.NewRequest(http.MethodGet, "/", nil)
	untrustedReq.RemoteAddr = "198.51.100.5:1234"
	untrustedReq.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := ClientIP(untrustedReq, trusted); got != "198.51.100.5" {
		t.Fatalf("untrusted XFF should be ignored, got %s", got)
	}

	trustedReq := httptest.NewRequest(http.MethodGet, "/", nil)
	trustedReq.RemoteAddr = "10.0.0.2:1234"
	trustedReq.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.5")
	if got := ClientIP(trustedReq, trusted); got != "203.0.113.9" {
		t.Fatalf("expected rightmost untrusted XFF IP, got %s", got)
	}
}
