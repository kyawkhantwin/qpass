package counter

import "context"

type Repository interface {
	List(ctx context.Context, branchID string, limit, offset int) ([]Counter, int, error)
	Get(ctx context.Context, branchID, id string) (Counter, error)
	GetByOperator(ctx context.Context, branchID, userID string) (Counter, error)
	Create(ctx context.Context, input CreateInput) (Counter, error)
	WithinTransaction(ctx context.Context, fn func(TxRepository) error) error
}

type TxRepository interface {
	Lock(ctx context.Context, branchID, id string) (Counter, error)
	LockByOperator(ctx context.Context, branchID, userID string) (Counter, error)
	HasActiveTicket(ctx context.Context, branchID, counterID string) (bool, error)
	BranchActive(ctx context.Context, branchID string) (exists, active bool, err error)
	Update(ctx context.Context, branchID, id string, input UpdateInput) (Counter, error)
	UpdateStatus(ctx context.Context, branchID, id, previous, status string) (Counter, error)
	LockOperator(ctx context.Context, userID string) (OperatorCandidate, error)
	SetOperator(ctx context.Context, branchID, id string, userID *string) (Counter, error)
	CountValidBranchServices(ctx context.Context, branchID string, serviceIDs []string) (int, error)
	ReplaceServices(ctx context.Context, branchID, counterID string, serviceIDs []string) error
	GetWithServices(ctx context.Context, branchID, id string) (Counter, error)
}
