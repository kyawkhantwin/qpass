package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimiter provides bounded, expiring per-key rate limiting using golang.org/x/time/rate.
type RateLimiter struct {
	mu         sync.Mutex
	entries    map[string]*limiterEntry
	maxEntries int
	ttl        time.Duration
	lastSweep  time.Time
	now        func() time.Time
}

// NewRateLimiter constructs a bounded rate limiter with automatic idle eviction.
func NewRateLimiter(maxEntries int, ttl time.Duration) *RateLimiter {
	if maxEntries <= 0 {
		maxEntries = 10000
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &RateLimiter{
		entries:    make(map[string]*limiterEntry),
		maxEntries: maxEntries,
		ttl:        ttl,
		now:        time.Now,
	}
}

// Allow reports whether key is permitted under the given per-second rate and burst.
func (l *RateLimiter) Allow(key string, rps rate.Limit, burst int) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) >= time.Minute {
		for k, entry := range l.entries {
			if now.Sub(entry.lastSeen) >= l.ttl {
				delete(l.entries, k)
			}
		}
		l.lastSweep = now
	}

	entry, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= l.maxEntries {
			return false
		}
		entry = &limiterEntry{limiter: rate.NewLimiter(rps, burst), lastSeen: now}
		l.entries[key] = entry
	} else {
		if entry.limiter.Limit() != rps || entry.limiter.Burst() != burst {
			entry.limiter.SetLimit(rps)
			entry.limiter.SetBurst(burst)
		}
		entry.lastSeen = now
	}

	return entry.limiter.AllowN(now, 1)
}

// ClientIP resolves the client IP, honoring X-Forwarded-For only when direct peer is in trusted.
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peerAddr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return host
	}
	if !isTrusted(peerAddr, trusted) {
		return peerAddr.String()
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return peerAddr.String()
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		cand, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			return peerAddr.String()
		}
		if !isTrusted(cand, trusted) {
			return cand.String()
		}
	}
	return peerAddr.String()
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// LimitHandler wraps next with a rate limit keyed by keyFn.
func LimitHandler(limiter *RateLimiter, prefix string, rps rate.Limit, burst int, retrySeconds int, keyFn func(*http.Request) string, next http.Handler) http.Handler {
	if limiter == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := prefix + ":" + keyFn(r)
		if !limiter.Allow(key, rps, burst) {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, retrySeconds)))
			Error(w, r, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many requests.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
