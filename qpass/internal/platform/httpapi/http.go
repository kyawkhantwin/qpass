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
	"strconv"
	"time"

	"github.com/google/uuid"
	"qpass/internal/platform/observability"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

// RequestID returns the per-request correlation identifier from ctx.
func RequestID(ctx context.Context) string {
	return observability.RequestID(ctx)
}

// Middleware attaches request ID, security headers, panic recovery, and access logging.
func Middleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := uuid.NewString()
		r = r.WithContext(observability.WithRequestID(r.Context(), id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		writer := &statusWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				observability.Log(r.Context(), logger, slog.LevelError, "http.request.panic", "HTTP handler panicked",
					slog.String("route", r.Pattern), slog.String("outcome", "FAILURE"))
				if writer.status == 0 {
					Error(writer, r, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "Internal server error.")
				}
			}
			status := writer.status
			if status == 0 {
				status = http.StatusOK
			}
			if status < 400 && (r.URL.Path == "/health/live" || r.URL.Path == "/health/ready" || r.URL.Path == "/health/messaging" || r.URL.Path == "/metrics") {
				return
			}
			duration := time.Since(start)
			observe(r.Pattern, status, duration, writer.bytes)
			level, outcome := slog.LevelInfo, "SUCCESS"
			switch {
			case status >= 500:
				level, outcome = slog.LevelError, "FAILURE"
			case status == 401 || status == 403:
				level, outcome = slog.LevelWarn, "DENIED"
			case status == 409:
				outcome = "CONFLICT"
			case status == 400 || status == 422:
				outcome = "INVALID"
			case status >= 400:
				outcome = "REJECTED"
			case duration >= time.Second && status != http.StatusSwitchingProtocols:
				level = slog.LevelWarn
			}
			ctx := r.Context()
			if writer.principal != nil {
				ctx = identity.WithPrincipal(ctx, *writer.principal)
			}
			observability.Log(ctx, logger, level, "http.request.completed", "HTTP request completed",
				slog.String("method", r.Method), slog.String("route", r.Pattern), slog.String("outcome", outcome),
				slog.String("error_code", writer.errorCode), slog.Int("status", status), slog.Int("bytes", writer.bytes), slog.Int64("duration_ms", duration.Milliseconds()))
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
	status    int
	bytes     int
	errorCode string
	principal *identity.Principal
}

// ObservePrincipal is called only after authentication succeeds.
func ObservePrincipal(w http.ResponseWriter, principal identity.Principal) {
	if writer, ok := w.(*statusWriter); ok {
		writer.principal = &principal
	}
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
	conn, buf, err := hj.Hijack()
	if err == nil && w.status == 0 {
		w.status = http.StatusSwitchingProtocols
	}
	return conn, buf, err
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
	if writer, ok := w.(*statusWriter); ok {
		writer.errorCode = code
	}
	write(w, status, map[string]any{
		"success":    false,
		"error":      map[string]any{"code": code, "message": message},
		"request_id": RequestID(r.Context()),
	})
}

func ValidationError(w http.ResponseWriter, r *http.Request, message string, details []apperror.FieldError) {
	if writer, ok := w.(*statusWriter); ok {
		writer.errorCode = "VALIDATION_ERROR"
	}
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
		if appErr.Status >= 500 {
			observability.Log(r.Context(), logger, slog.LevelError, "http.request.failed", "Application operation failed",
				append(observability.ErrorFields(err), slog.String("api_error_code", appErr.Code),
					slog.String("route", r.Pattern), slog.String("outcome", "FAILURE"))...)
		}
		if len(appErr.Details) > 0 {
			ValidationError(w, r, appErr.Message, appErr.Details)
			return
		}
		Error(w, r, appErr.Status, appErr.Code, appErr.Message)
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		observability.Log(r.Context(), logger, slog.LevelWarn, "http.request.timeout", "Request deadline exceeded",
			append(observability.ErrorFields(err), slog.String("route", r.Pattern), slog.String("outcome", "TIMEOUT"))...)
		Error(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Request timed out.")
		return
	}
	observability.Log(r.Context(), logger, slog.LevelError, "http.request.failed", "Unexpected application failure",
		append(observability.ErrorFields(err), slog.String("route", r.Pattern), slog.String("outcome", "FAILURE"))...)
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
