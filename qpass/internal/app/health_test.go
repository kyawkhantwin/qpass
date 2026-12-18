package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		name, path  string
		ready, dbUp bool
		want        int
	}{
		{"live without database", "/health/live", false, false, 200},
		{"ready with database", "/health/ready", true, true, 200},
		{"database unavailable", "/health/ready", true, false, 503},
		{"draining", "/health/ready", false, true, 503},
		{"legacy business routes unavailable", "/tickets", true, true, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ready atomic.Bool
			ready.Store(tc.ready)
			handler := healthRouter(func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); !ok {
					t.Error("database health check has no deadline")
				}
				if !tc.dbUp {
					return errors.New("database details")
				}
				return nil
			}, &ready, time.Second, "1.6.0")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
			if tc.want != 404 {
				wantStatus := "UP"
				if tc.want == 503 {
					wantStatus = "DOWN"
				}
				var body map[string]string
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
					len(body) != 2 || body["status"] != wantStatus || body["version"] != "1.6.0" {
					t.Fatalf("unexpected public response %s", response.Body.String())
				}
			}
		})
	}
}
