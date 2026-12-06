package observability

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"qpass/internal/shared/identity"
)

func TestLogPreservesDiagnosticContextAndDropsSecrets(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{ReplaceAttr: SafeAttribute}))
	ctx := identity.WithPrincipal(WithRequestID(context.Background(), "req-example"), identity.Principal{
		Subject: "operator-example", ActorType: "USER", Role: "OPERATOR", BranchID: "branch-example",
	})
	err := &TransactionError{State: "ROLLED_BACK", Err: &StageError{Stage: "AUDIT_PERSISTENCE", Err: &pgconn.PgError{
		Code: "23502", ConstraintName: "queue_event_required", Detail: "fake-private-db-value",
	}}}
	attrs := append(ErrorFields(err), slog.Group("request", slog.String("access_token", "fake-access-token")),
		slog.Any("arbitrary", []string{"fake-arbitrary-value"}))
	Log(ctx, logger, slog.LevelError, "http.request.failed", "Unexpected application failure", attrs...)
	got := output.String()
	for _, want := range []string{"req-example", "operator-example", "branch-example", "AUDIT_PERSISTENCE_FAILED", "ROLLED_BACK", "23502", "queue_event_required"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "fake-") {
		t.Fatalf("sensitive value appeared in log: %s", got)
	}
}
