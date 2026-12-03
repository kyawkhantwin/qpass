package report

import "context"

type BranchMeta struct {
	ID       string
	Timezone string
}

type Repository interface {
	BranchMeta(ctx context.Context, branchID string) (BranchMeta, error)
	Dashboard(ctx context.Context, branchID, timezone, businessDate string) (Dashboard, error)
	Summary(ctx context.Context, branchID, timezone, fromDate, toDate string) (SummaryReport, error)
}
