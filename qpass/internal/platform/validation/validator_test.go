package validation

import (
	"errors"
	"testing"

	"qpass/internal/shared/apperror"
)

func TestValidator(t *testing.T) {
	v := New()
	type sample struct {
		ServiceID string `json:"service_id" validate:"required,uuid"`
		Priority  int    `json:"priority" validate:"gte=0,lte=100"`
	}

	if err := v.Validate(sample{ServiceID: "00000000-0000-4000-8000-000000000001", Priority: 1}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err := v.Validate(sample{ServiceID: "bad", Priority: 150})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected apperror.Error, got %v", err)
	}
	if appErr.Code != "VALIDATION_ERROR" || len(appErr.Details) != 2 {
		t.Fatalf("unexpected validation error: %+v", appErr)
	}
	if appErr.Details[0].Field != "service_id" || appErr.Details[0].Code != "INVALID_UUID" {
		t.Fatalf("unexpected first field detail: %+v", appErr.Details[0])
	}
}
