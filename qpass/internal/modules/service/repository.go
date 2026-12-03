package service

import "context"

type Repository interface {
	List(ctx context.Context, branchID string, activeOnly bool, limit, offset int) ([]QueueService, int, error)
	Get(ctx context.Context, branchID, id string) (QueueService, error)
	Create(ctx context.Context, input CreateInput) (QueueService, error)
	Update(ctx context.Context, branchID, id string, input UpdateInput) (QueueService, error)
	BranchActive(ctx context.Context, branchID string) (exists, active bool, err error)
}
