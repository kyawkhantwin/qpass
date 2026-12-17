package app

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

func healthRouter(ping func(context.Context) error, ready *atomic.Bool, timeout time.Duration, version string) *http.ServeMux {
	router := http.NewServeMux()
	router.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		writeHealth(w, http.StatusOK, "UP", version)
	})
	router.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if ready.Load() {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			if ping(ctx) == nil && ready.Load() {
				writeHealth(w, http.StatusOK, "UP", version)
				return
			}
		}
		writeHealth(w, http.StatusServiceUnavailable, "DOWN", version)
	})
	return router
}

func writeHealth(w http.ResponseWriter, code int, status, version string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": status, "version": version})
}
