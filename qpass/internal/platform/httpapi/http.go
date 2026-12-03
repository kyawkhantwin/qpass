package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/google/uuid"
	"qpass/internal/shared/apperror"
)

type requestKey struct{}

// RequestID returns the per-request correlation identifier from ctx.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestKey{}).(string)
	return id
}

// Middleware attaches request ID, security headers, panic recovery, and access logging.
func Middleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := uuid.NewString()
		r = r.WithContext(context.WithValue(r.Context(), requestKey{}, id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		writer := &statusWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("HTTP handler panic", "request_id", id, "route", r.Pattern, "panic", rec, "stack", string(debug.Stack()))
				if writer.status == 0 {
					Error(writer, r, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "Internal server error.")
				}
			}
			logger.Info("HTTP request", "request_id", id, "method", r.Method, "route", r.Pattern,
				"status", writer.status, "bytes", writer.bytes, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(writer, r)
	})
}

// WithTimeout bounds normal REST handler execution time without wrapping WebSocket upgrades.
func WithTimeout(timeout time.Duration, next http.Handler) http.Handler {
	if timeout <= 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

// Hijack preserves WebSocket upgrade compatibility through access-logging middleware.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	if w.status == 0 {
		w.status = http.StatusSwitchingProtocols
	}
	return hj.Hijack()
}

// Flush preserves streaming compatibility when supported by the underlying writer.
func (w *statusWriter) Flush() {
	if fl, ok := w.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func Success(w http.ResponseWriter, r *http.Request, status int, data any) {
	write(w, status, map[string]any{"success": true, "data": data, "request_id": RequestID(r.Context())})
}

func Page(w http.ResponseWriter, r *http.Request, data any, page, size, total int) {
	totalPages := 0
	if total > 0 && size > 0 {
		totalPages = (total + size - 1) / size
	}
	pagination := map[string]int{"page": page, "page_size": size, "total": total, "total_pages": totalPages}
	write(w, http.StatusOK, map[string]any{"success": true, "data": data, "pagination": pagination, "request_id": RequestID(r.Context())})
}

func Error(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	write(w, status, map[string]any{
		"success":    false,
		"error":      map[string]any{"code": code, "message": message},
		"request_id": RequestID(r.Context()),
	})
}

func ValidationError(w http.ResponseWriter, r *http.Request, message string, details []apperror.FieldError) {
	if message == "" {
		message = "The request contains invalid fields."
	}
	write(w, http.StatusUnprocessableEntity, map[string]any{
		"success": false,
		"error": map[string]any{
			"code":    "VALIDATION_ERROR",
			"message": message,
			"details": details,
		},
		"request_id": RequestID(r.Context()),
	})
}

func WriteAppError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		if len(appErr.Details) > 0 {
			ValidationError(w, r, appErr.Message, appErr.Details)
			return
		}
		Error(w, r, appErr.Status, appErr.Code, appErr.Message)
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		Error(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Request timed out.")
		return
	}
	if logger != nil {
		logger.Error("unhandled application error", "request_id", RequestID(r.Context()), "route", r.Pattern, "error", err)
	}
	Error(w, r, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "Internal server error.")
}

func write(w http.ResponseWriter, status int, body any) {
	raw, err := json.Marshal(body)
	if err != nil {
		raw = []byte(`{"success":false,"error":{"code":"INTERNAL_SERVER_ERROR","message":"Internal server error."}}`)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}

func Decode(w http.ResponseWriter, r *http.Request, input any, maxBytes int64) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		Error(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Send an application/json request.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var object json.RawMessage
	err = decoder.Decode(&object)
	if err == nil {
		err = decoder.Decode(new(any))
		trimmed := bytes.TrimSpace(object)
		if err == io.EOF && len(trimmed) > 0 && trimmed[0] == '{' {
			strict := json.NewDecoder(bytes.NewReader(trimmed))
			strict.DisallowUnknownFields()
			err = strict.Decode(input)
			if err == nil {
				return true
			}
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		Error(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body is too large.")
	} else {
		Error(w, r, http.StatusBadRequest, "INVALID_JSON", "Expected one JSON object with valid fields.")
	}
	return false
}

// ParsePagination reads standard page and page_size query parameters.
func ParsePagination(r *http.Request) (page, size int, ok bool) {
	p, okP := parseBoundedInt(r.URL.Query().Get("page"), 1, 1000000)
	s, okS := parseBoundedInt(r.URL.Query().Get("page_size"), 20, 100)
	if !okP || !okS {
		return 0, 0, false
	}
	return p, s, true
}

func parseBoundedInt(value string, fallback, maxVal int) (int, bool) {
	if value == "" {
		return fallback, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 1 && n <= maxVal
}

// ParseUUIDParam validates a strict canonical UUID path parameter.
func ParseUUIDParam(r *http.Request, param string) (string, bool) {
	raw := r.PathValue(param)
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || len(raw) != 36 || id.String() != raw {
		return "", false
	}
	return id.String(), true
}
