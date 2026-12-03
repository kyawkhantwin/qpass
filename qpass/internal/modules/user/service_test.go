package user

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type fakeHasher struct{}

func (fakeHasher) Hash(_ context.Context, password string) (string, error) {
	return "hashed:" + password, nil
}

type fakeUserRepo struct {
	users      map[string]User
	assigned   bool
	openOrBusy bool
}

func (f *fakeUserRepo) List(_ context.Context, branchID *string, _, _ int) ([]User, int, error) {
	var out []User
	for _, u := range f.users {
		if branchID == nil || (u.BranchID != nil && *u.BranchID == *branchID) {
			out = append(out, u)
		}
	}
	return out, len(out), nil
}
func (f *fakeUserRepo) Get(_ context.Context, id string, branchID *string) (User, error) {
	u, ok := f.users[id]
	if !ok || (branchID != nil && (u.BranchID == nil || *u.BranchID != *branchID)) {
		return User{}, apperror.NotFound("User not found.")
	}
	return u, nil
}
func (f *fakeUserRepo) Create(_ context.Context, in CreateInput) (User, error) {
	u := User{ID: uuid.NewString(), BranchID: in.BranchID, Username: in.Username, DisplayName: in.DisplayName, Role: in.Role, Active: true, TokenVersion: 1}
	f.users[u.ID] = u
	return u, nil
}
func (f *fakeUserRepo) WithinTransaction(_ context.Context, fn func(TxRepository) error) error {
	return fn(f)
}
func (f *fakeUserRepo) Lock(_ context.Context, id string) (User, error) {
	u, ok := f.users[id]
	if !ok {
		return User{}, apperror.NotFound("User not found.")
	}
	return u, nil
}
func (f *fakeUserRepo) BranchExistsAndActive(context.Context, string) (bool, bool, error) {
	return true, true, nil
}
func (f *fakeUserRepo) HasCounterAssignment(context.Context, string) (bool, bool, error) {
	return f.assigned, f.openOrBusy, nil
}
func (f *fakeUserRepo) Update(_ context.Context, id string, in UpdateInput) (User, error) {
	u := f.users[id]
	if in.DisplayName != nil {
		u.DisplayName = *in.DisplayName
	}
	if in.Role != nil {
		u.Role = *in.Role
	}
	if in.ClearBranchID {
		u.BranchID = nil
	} else if in.BranchID != nil {
		u.BranchID = in.BranchID
	}
	if in.Active != nil {
		u.Active = *in.Active
	}
	if in.IncrementTokenVer {
		u.TokenVersion++
	}
	f.users[id] = u
	return u, nil
}

func TestUserServiceRules(t *testing.T) {
	ygn := uuid.NewString()
	mdy := uuid.NewString()
	repo := &fakeUserRepo{users: make(map[string]User)}
	svc := Service{Repo: repo, Passwords: fakeHasher{}}

	adminActor := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Admin, BranchID: ygn}
	superActor := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.SuperAdmin}

	// Branch admin cannot create ADMIN or SUPER_ADMIN.
	if _, err := svc.Create(context.Background(), adminActor, CreateRequest{
		Username: "admin2", DisplayName: "Admin 2", Password: "very-strong-password", Role: identity.Admin, BranchID: &ygn,
	}); !errors.Is(err, apperror.Forbidden("")) {
		t.Fatalf("expected FORBIDDEN, got %v", err)
	}

	// Branch admin cannot create operator in another branch.
	if _, err := svc.Create(context.Background(), adminActor, CreateRequest{
		Username: "op1", DisplayName: "Op 1", Password: "very-strong-password", Role: identity.Operator, BranchID: &mdy,
	}); !errors.Is(err, apperror.BranchDenied("")) {
		t.Fatalf("expected BRANCH_ACCESS_DENIED, got %v", err)
	}

	// Branch admin creates operator in own branch.
	op, err := svc.Create(context.Background(), adminActor, CreateRequest{
		Username: "op1", DisplayName: "Op 1", Password: "very-strong-password", Role: identity.Operator,
	})
	if err != nil || op.BranchID == nil || *op.BranchID != ygn {
		t.Fatalf("expected operator in Yangon, got %+v, err=%v", op, err)
	}

	// Deactivation blocked while assigned to counter.
	repo.assigned = true
	inactive := false
	if _, err := svc.Update(context.Background(), superActor, op.ID, UpdateRequest{Active: &inactive}); !errors.Is(err, apperror.Conflict("USER_ASSIGNED_TO_COUNTER", "")) {
		t.Fatalf("expected USER_ASSIGNED_TO_COUNTER, got %v", err)
	}

	// Deactivation succeeds once unassigned and increments token_version.
	repo.assigned = false
	updated, err := svc.Update(context.Background(), superActor, op.ID, UpdateRequest{Active: &inactive})
	if err != nil || updated.Active || updated.TokenVersion != 2 {
		t.Fatalf("expected deactivated user with token_version=2, got %+v, err=%v", updated, err)
	}
}
