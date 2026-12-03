package report

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type fakeReportRepo struct {
	tz string
}

func (f fakeReportRepo) BranchMeta(_ context.Context, branchID string) (BranchMeta, error) {
	return BranchMeta{ID: branchID, Timezone: f.tz}, nil
}
func (f fakeReportRepo) Dashboard(_ context.Context, branchID, tz, date string) (Dashboard, error) {
	return Dashboard{BranchID: branchID, Timezone: tz, BusinessDate: date}, nil
}
func (f fakeReportRepo) Summary(_ context.Context, branchID, tz, from, to string) (SummaryReport, error) {
	return SummaryReport{BranchID: branchID, Timezone: tz, FromDate: from, ToDate: to}, nil
}

func TestReportDateValidationAndBranchScope(t *testing.T) {
	ygn := uuid.NewString()
	mdy := uuid.NewString()
	admin := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Admin, BranchID: ygn}
	svc := Service{Repo: fakeReportRepo{tz: "Asia/Yangon"}, Now: func() time.Time {
		return time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC) // 2026-12-04 in Yangon
	}}

	if _, err := svc.Dashboard(context.Background(), admin, mdy); !errors.Is(err, apperror.BranchDenied("")) {
		t.Fatalf("expected branch denied, got %v", err)
	}
	dash, err := svc.Dashboard(context.Background(), admin, "")
	if err != nil || dash.BusinessDate != "2026-12-04" {
		t.Fatalf("unexpected dashboard: %+v, err=%v", dash, err)
	}
	if _, err := svc.Summary(context.Background(), admin, "", "2026-01-01", "2026-06-01"); !errors.Is(err, apperror.Validation("")) {
		t.Fatalf("expected validation error for >90 day window, got %v", err)
	}
	if _, err := svc.Summary(context.Background(), admin, "", "2026-12-05", "2026-12-01"); !errors.Is(err, apperror.Validation("")) {
		t.Fatalf("expected validation error for inverted date range, got %v", err)
	}
}
