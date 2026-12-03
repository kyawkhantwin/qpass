package user

import "context"

// Repository defines persistence operations for staff accounts.
type Repository interface {
	List(ctx context.Context, branchID *string, limit, offset int) ([]User, int, error)
	Get(ctx context.Context, id string, branchID *string) (User, error)
	Create(ctx context.Context, input CreateInput) (User, error)
	WithinTransaction(ctx context.Context, fn func(TxRepository) error) error
}

// TxRepository exposes transaction-bound operations for atomic user updates.
type TxRepository interface {
	Lock(ctx context.Context, id string) (User, error)
	BranchExistsAndActive(ctx context.Context, branchID string) (exists, active bool, err error)
	HasCounterAssignment(ctx context.Context, userID string) (assigned bool, openOrBusy bool, err error)
	Update(ctx context.Context, id string, input UpdateInput) (User, error)
}
