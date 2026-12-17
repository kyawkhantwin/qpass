package app

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

type healthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

func healthRouter(ping func(context.Context) error, ready *atomic.Bool, timeout time.Duration, version string) *http.ServeMux {
	router := http.NewServeMux()
	up := healthResponse{Status: "UP", Version: version}
	down := healthResponse{Status: "DOWN", Version: version}
	router.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		writeHealth(w, http.StatusOK, up)
	})
	router.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if ready.Load() {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			if ping(ctx) == nil && ready.Load() {
				writeHealth(w, http.StatusOK, up)
				return
			}
		}
		writeHealth(w, http.StatusServiceUnavailable, down)
	})
	return router
}

func writeHealth(w http.ResponseWriter, code int, body healthResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
