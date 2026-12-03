package app

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"
)

func healthRouter(ping func(context.Context) error, ready *atomic.Bool, timeout time.Duration) *http.ServeMux {
	router := http.NewServeMux()
	router.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		writeHealth(w, http.StatusOK, `{"status":"UP"}`)
	})
	router.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if ready.Load() {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			if ping(ctx) == nil && ready.Load() {
				writeHealth(w, http.StatusOK, `{"status":"UP"}`)
				return
			}
		}
		writeHealth(w, http.StatusServiceUnavailable, `{"status":"DOWN"}`)
	})
	return router
}

func writeHealth(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}
