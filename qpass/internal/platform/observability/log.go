package observability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"qpass/internal/shared/identity"
)

type requestKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestKey{}).(string)
	return id
}

func Log(ctx context.Context, logger *slog.Logger, level slog.Level, event, message string, attrs ...slog.Attr) {
	if logger == nil || !logger.Enabled(ctx, level) {
		return
	}
	fields := []slog.Attr{slog.String("event", event), slog.String("event_id", uuid.NewString())}
	if id := RequestID(ctx); id != "" {
		fields = append(fields, slog.String("request_id", id))
	}
	if p, ok := identity.FromContext(ctx); ok {
		fields = append(fields, slog.String("actor_id", p.Subject), slog.String("actor_type", p.ActorType),
			slog.String("actor_role", p.Role), slog.String("branch_id", p.BranchID))
	}
	logger.LogAttrs(ctx, level, message, append(fields, attrs...)...)
}

// StageError preserves the underlying error for classification and HTTP mapping.
type StageError struct {
	Stage string
	Err   error
}

type TransactionError struct {
	State string
	Err   error
}

func (e *TransactionError) Error() string { return e.Err.Error() }
func (e *TransactionError) Unwrap() error { return e.Err }

func (e *StageError) Error() string { return e.Stage + ": " + e.Err.Error() }
func (e *StageError) Unwrap() error { return e.Err }

var constraintName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)
var sqlState = regexp.MustCompile(`^[0-9A-Z]{5}$`)

// SafeAttribute also applies to attributes inside slog groups.
func SafeAttribute(groups []string, attr slog.Attr) slog.Attr {
	key := strings.ToLower(attr.Key)
	switch key {
	case "error", "err", "panic", "stack", "stack_trace", "authorization", "cookie", "set-cookie",
		"password", "password_hash", "pin", "jwt", "token", "access_token", "refresh_token", "device_secret",
		"secret", "csrf", "csrf_token", "database_url", "dsn", "headers", "body", "payload",
		"request_body", "response_body", "query", "sql", "sql_args", "detail":
		return slog.Attr{}
	}
	if attr.Value.Kind() == slog.KindAny {
		return slog.Attr{}
	}
	if len(groups) == 0 && attr.Key == slog.TimeKey {
		return slog.Time("timestamp", attr.Value.Time().UTC())
	}
	if len(groups) == 0 && attr.Key == slog.MessageKey {
		attr.Key = "message"
	}
	return attr
}

// ErrorFields never emits exception messages, SQL, or values from PostgreSQL Detail.
func ErrorFields(err error) []slog.Attr {
	code, category := "UNCLASSIFIED_FAILURE", "UNKNOWN"
	var pg *pgconn.PgError
	var network net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		code, category = "DEADLINE_EXCEEDED", "TIMEOUT"
	case errors.Is(err, context.Canceled):
		code, category = "REQUEST_CANCELLED", "CANCELLED"
	case errors.As(err, &pg):
		code, category = "DATABASE_OPERATION_FAILED", "DATABASE"
		switch pg.Code {
		case "40P01":
			code = "DATABASE_DEADLOCK"
		case "40001":
			code = "DATABASE_SERIALIZATION_FAILURE"
		case "23502", "23503", "23505", "23514":
			code = "DATABASE_CONSTRAINT_VIOLATION"
		case "57014":
			code = "DATABASE_QUERY_CANCELLED"
		}
	case errors.As(err, &network):
		code, category = "NETWORK_OPERATION_FAILED", "NETWORK"
	}
	fields := []slog.Attr{slog.String("error_code", code), slog.String("error_category", category),
		slog.String("error_type", fmt.Sprintf("%T", err))}
	if pg != nil {
		if sqlState.MatchString(pg.Code) {
			fields = append(fields, slog.String("sqlstate", pg.Code))
		}
		if constraintName.MatchString(pg.ConstraintName) {
			fields = append(fields, slog.String("constraint", pg.ConstraintName))
		}
	}
	var stage *StageError
	if errors.As(err, &stage) {
		fields = append(fields, slog.String("failed_stage", stage.Stage))
		if stage.Stage == "AUDIT_PERSISTENCE" {
			fields[0] = slog.String("error_code", "AUDIT_PERSISTENCE_FAILED")
		}
	}
	var tx *TransactionError
	if errors.As(err, &tx) {
		fields = append(fields, slog.String("transaction_state", tx.State))
	}
	return fields
}
