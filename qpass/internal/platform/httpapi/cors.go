package httpapi

import (
	"net/http"
	"slices"
	"strings"
)

func CORS(next http.Handler, origins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		requested := r.Header.Get("Access-Control-Request-Method")
		if origin != "" && slices.Contains(origins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
			if r.Method == http.MethodOptions && requested != "" {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				if !slices.Contains([]string{"GET", "POST", "PATCH", "PUT"}, requested) {
					Error(w, r, 403, "FORBIDDEN", "CORS method is not allowed.")
					return
				}
				for _, header := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
					switch strings.ToLower(strings.TrimSpace(header)) {
					case "", "authorization", "content-type":
					default:
						Error(w, r, 403, "FORBIDDEN", "CORS header is not allowed.")
						return
					}
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
