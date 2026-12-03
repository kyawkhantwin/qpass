package report

import (
	"log/slog"
	"net/http"

	"golang.org/x/time/rate"
	"qpass/internal/platform/httpapi"
	"qpass/internal/shared/identity"
)

func Register(mux *http.ServeMux, secure func(string, http.HandlerFunc) http.Handler, s Service, limiter *httpapi.RateLimiter, logger *slog.Logger) {
	reportLimit := func(next http.HandlerFunc) http.Handler {
		return httpapi.LimitHandler(limiter, "report", rate.Limit(10.0/60.0), 10, 60, func(r *http.Request) string {
			if p, ok := identity.FromContext(r.Context()); ok {
				return p.Subject
			}
			return r.RemoteAddr
		}, next)
	}

	mux.Handle("GET /api/v1/admin/dashboard", secure("report.read", func(w http.ResponseWriter, r *http.Request) {
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		dashboard, err := s.Dashboard(r.Context(), actor, r.URL.Query().Get("branch_id"))
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		httpapi.Success(w, r, http.StatusOK, dashboard)
	}))

	mux.Handle("GET /api/v1/admin/reports/summary", secure("report.read", reportLimit(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := identity.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.")
			return
		}
		q := r.URL.Query()
		summary, err := s.Summary(r.Context(), actor, q.Get("branch_id"), q.Get("from"), q.Get("to"))
		if err != nil {
			httpapi.WriteAppError(w, r, logger, err)
			return
		}
		httpapi.Success(w, r, http.StatusOK, summary)
	}).ServeHTTP))
}
