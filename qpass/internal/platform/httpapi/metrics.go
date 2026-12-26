package httpapi

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

type counts struct{ requests, failed, elapsed, bytes atomic.Int64 }

// Only ServeMux patterns enter this registry. Never label by URL or resource ID.
var tracked sync.Map

func observe(pattern string, status int, d time.Duration, size int) {
	if pattern == "" {
		pattern = "unmatched"
	}
	value, ok := tracked.Load(pattern)
	if !ok {
		value, _ = tracked.LoadOrStore(pattern, &counts{})
	}
	c := value.(*counts)
	c.requests.Add(1)
	if status >= 400 {
		c.failed.Add(1)
	}
	c.elapsed.Add(d.Nanoseconds())
	c.bytes.Add(int64(size))
}
func WriteMetrics(w io.Writer) {
	tracked.Range(func(key, value any) bool {
		c := value.(*counts)
		fmt.Fprintf(w, "qpass_requests_total{route=%q} %d\nqpass_errors_total{route=%q} %d\nqpass_duration_seconds_sum{route=%q} %g\nqpass_response_bytes_total{route=%q} %d\n", key, c.requests.Load(), key, c.failed.Load(), key, float64(c.elapsed.Load())/1e9, key, c.bytes.Load())
		return true
	})
}
