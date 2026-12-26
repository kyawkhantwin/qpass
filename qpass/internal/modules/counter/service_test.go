package counter

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type fakeCounterRepo struct {
	c           Counter
	busy        bool
	candidate   OperatorCandidate
	validSvcCnt int
}

func (f *fakeCounterRepo) List(context.Context, string, int, int) ([]Counter, int, error) {
	return []Counter{f.c}, 1, nil
}
func (f *fakeCounterRepo) Get(context.Context, string, string) (Counter, error) { return f.c, nil }
func (f *fakeCounterRepo) GetByOperator(context.Context, string, string) (Counter, error) {
	return f.c, nil
}
func (f *fakeCounterRepo) Create(_ context.Context, in CreateInput) (Counter, error) {
	f.c = Counter{ID: uuid.NewString(), BranchID: in.BranchID, Code: in.Code, Name: in.Name, Status: StatusClosed, Active: true}
	return f.c, nil
}
func (f *fakeCounterRepo) WithinTransaction(_ context.Context, fn func(TxRepository) error) error {
	return fn(f)
}
func (f *fakeCounterRepo) Lock(context.Context, string, string) (Counter, error) { return f.c, nil }
func (f *fakeCounterRepo) LockByOperator(context.Context, string, string) (Counter, error) {
	return f.c, nil
}
func (f *fakeCounterRepo) HasActiveTicket(context.Context, string, string) (bool, error) {
	return f.busy, nil
}
func (f *fakeCounterRepo) BranchActive(context.Context, string) (bool, bool, error) {
	return true, true, nil
}
func (f *fakeCounterRepo) Update(_ context.Context, _ string, _ string, in UpdateInput) (Counter, error) {
	if in.Active != nil {
		f.c.Active = *in.Active
	}
	return f.c, nil
}
func (f *fakeCounterRepo) UpdateStatus(_ context.Context, _ string, _ string, _ string, status string) (Counter, error) {
	f.c.Status = status
	return f.c, nil
}
func (f *fakeCounterRepo) LockOperator(context.Context, string) (OperatorCandidate, error) {
	return f.candidate, nil
}
func (f *fakeCounterRepo) SetOperator(_ context.Context, _ string, _ string, userID *string) (Counter, error) {
	f.c.UserID = userID
	return f.c, nil
}
func (f *fakeCounterRepo) CountValidBranchServices(context.Context, string, []string) (int, error) {
	return f.validSvcCnt, nil
}
func (f *fakeCounterRepo) ReplaceServices(_ context.Context, _ string, _ string, serviceIDs []string) error {
	f.c.ServiceIDs = serviceIDs
	return nil
}
func (f *fakeCounterRepo) GetWithServices(context.Context, string, string) (Counter, error) {
	return f.c, nil
}

func TestCounterLifecycleAndOperatorRules(t *testing.T) {
	ygn := uuid.NewString()
	mdy := uuid.NewString()
	opID := uuid.NewString()
	admin := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Admin, BranchID: ygn}
	op := identity.Principal{Subject: opID, ActorType: "USER", Role: identity.Operator, BranchID: ygn}

	repo := &fakeCounterRepo{
		c:         Counter{ID: uuid.NewString(), BranchID: ygn, Code: "C01", Name: "Counter 1", Status: StatusClosed, Active: true},
		candidate: OperatorCandidate{ID: opID, BranchID: &mdy, Role: identity.Operator, Active: true},
	}
	svc := Service{Repo: repo}

	// Cross-branch operator assignment denied.
	if _, err := svc.SetOperator(context.Background(), admin, "", repo.c.ID, SetOperatorRequest{UserID: &opID}); !errors.Is(err, apperror.BranchDenied("")) {
		t.Fatalf("expected branch denied for cross-branch operator, got %v", err)
	}

	// Same branch non-operator rejected.
	repo.candidate = OperatorCandidate{ID: opID, BranchID: &ygn, Role: identity.Admin, Active: true}
	if _, err := svc.SetOperator(context.Background(), admin, "", repo.c.ID, SetOperatorRequest{UserID: &opID}); !errors.Is(err, apperror.Validation("")) {
		t.Fatalf("expected validation error for non-operator, got %v", err)
	}

	// Valid operator assigned.
	repo.candidate = OperatorCandidate{ID: opID, BranchID: &ygn, Role: identity.Operator, Active: true}
	if c, err := svc.SetOperator(context.Background(), admin, "", repo.c.ID, SetOperatorRequest{UserID: &opID}); err != nil || c.UserID == nil || *c.UserID != opID {
		t.Fatalf("expected operator assigned, got %+v, err=%v", c, err)
	}

	// Open -> Pause -> Resume -> Close blocked by active ticket -> Close allowed.
	if c, err := svc.Open(context.Background(), op); err != nil || c.Status != StatusOpen {
		t.Fatalf("open failed: %+v, err=%v", c, err)
	}
	if c, err := svc.Pause(context.Background(), op); err != nil || c.Status != StatusPaused {
		t.Fatalf("pause failed: %+v, err=%v", c, err)
	}
	if _, err := svc.Open(context.Background(), op); !errors.Is(err, apperror.Conflict("INVALID_COUNTER_TRANSITION", "")) {
		t.Fatalf("opening paused counter should require resume, got %v", err)
	}
	if c, err := svc.Resume(context.Background(), op); err != nil || c.Status != StatusOpen {
		t.Fatalf("resume failed: %+v, err=%v", c, err)
	}
	repo.busy = true
	if _, err := svc.Close(context.Background(), op); !errors.Is(err, apperror.Conflict("COUNTER_BUSY", "")) {
		t.Fatalf("expected COUNTER_BUSY when closing with active ticket, got %v", err)
	}
	repo.busy = false
	if c, err := svc.Close(context.Background(), op); err != nil || c.Status != StatusClosed {
		t.Fatalf("close failed: %+v, err=%v", c, err)
	}
}
