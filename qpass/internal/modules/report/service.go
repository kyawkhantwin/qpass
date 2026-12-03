package report

import (
	"context"
	"strings"
	"time"

	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type Service struct {
	Repo Repository
	Now  func() time.Time
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s Service) Dashboard(ctx context.Context, actor identity.Principal, requestedBranch string) (Dashboard, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return Dashboard{}, err
	}
	meta, err := s.Repo.BranchMeta(ctx, branchID)
	if err != nil {
		return Dashboard{}, err
	}
	loc, err := time.LoadLocation(meta.Timezone)
	if err != nil {
		return Dashboard{}, apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
	}
	bDate := s.now().In(loc).Format(time.DateOnly)
	return s.Repo.Dashboard(ctx, branchID, meta.Timezone, bDate)
}

func (s Service) Summary(ctx context.Context, actor identity.Principal, requestedBranch, fromRaw, toRaw string) (SummaryReport, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return SummaryReport{}, err
	}
	meta, err := s.Repo.BranchMeta(ctx, branchID)
	if err != nil {
		return SummaryReport{}, err
	}
	loc, err := time.LoadLocation(meta.Timezone)
	if err != nil {
		return SummaryReport{}, apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
	}
	today := s.now().In(loc).Format(time.DateOnly)
	if strings.TrimSpace(fromRaw) == "" {
		fromRaw = today
	}
	if strings.TrimSpace(toRaw) == "" {
		toRaw = fromRaw
	}
	fromDate, err := time.Parse(time.DateOnly, fromRaw)
	if err != nil || fromDate.Format(time.DateOnly) != fromRaw {
		return SummaryReport{}, apperror.Validation("from must use YYYY-MM-DD format.", apperror.FieldError{
			Field: "from", Code: "INVALID_DATE", Message: "from must use YYYY-MM-DD format.",
		})
	}
	toDate, err := time.Parse(time.DateOnly, toRaw)
	if err != nil || toDate.Format(time.DateOnly) != toRaw {
		return SummaryReport{}, apperror.Validation("to must use YYYY-MM-DD format.", apperror.FieldError{
			Field: "to", Code: "INVALID_DATE", Message: "to must use YYYY-MM-DD format.",
		})
	}
	if toDate.Before(fromDate) {
		return SummaryReport{}, apperror.Validation("to date must be on or after from date.")
	}
	if toDate.Sub(fromDate) > 90*24*time.Hour {
		return SummaryReport{}, apperror.Validation("Report date range cannot exceed 90 days.")
	}
	return s.Repo.Summary(ctx, branchID, meta.Timezone, fromRaw, toRaw)
}

func resolveBranch(actor identity.Principal, requested string) (string, error) {
	branchID, err := actor.ResolveBranch(strings.TrimSpace(requested))
	if err == nil {
		return branchID, nil
	}
	if err == identity.ErrBranchAccess {
		return "", apperror.BranchDenied("Branch access denied.")
	}
	return "", apperror.Validation("A valid branch_id is required.", apperror.FieldError{
		Field: "branch_id", Code: "REQUIRED", Message: "branch_id is required.",
	})
}
