package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type fakeServiceRepo struct {
	branchActive bool
	items        []QueueService
}

func (f *fakeServiceRepo) List(_ context.Context, _ string, activeOnly bool, _, _ int) ([]QueueService, int, error) {
	var out []QueueService
	for _, s := range f.items {
		if !activeOnly || s.Active {
			out = append(out, s)
		}
	}
	return out, len(out), nil
}
func (f *fakeServiceRepo) Get(context.Context, string, string) (QueueService, error) {
	return f.items[0], nil
}
func (f *fakeServiceRepo) Create(_ context.Context, in CreateInput) (QueueService, error) {
	s := QueueService{ID: uuid.NewString(), BranchID: in.BranchID, Name: in.Name, Prefix: in.Prefix, DisplayOrder: in.DisplayOrder, Active: true}
	f.items = append(f.items, s)
	return s, nil
}
func (f *fakeServiceRepo) Update(context.Context, string, string, UpdateInput) (QueueService, error) {
	return f.items[0], nil
}
func (f *fakeServiceRepo) BranchActive(context.Context, string) (bool, bool, error) {
	return true, f.branchActive, nil
}

func TestServiceValidationAndBranchIsolation(t *testing.T) {
	ygn := uuid.NewString()
	mdy := uuid.NewString()
	repo := &fakeServiceRepo{branchActive: true}
	svc := Service{Repo: repo}
	admin := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Admin, BranchID: ygn}

	if _, err := svc.Create(context.Background(), admin, CreateRequest{Name: "Reg", Prefix: "A1"}); !errors.Is(err, apperror.Validation("")) {
		t.Fatalf("expected validation error for non-alpha prefix, got %v", err)
	}
	if _, err := svc.Create(context.Background(), admin, CreateRequest{BranchID: mdy, Name: "Reg", Prefix: "A"}); !errors.Is(err, apperror.BranchDenied("")) {
		t.Fatalf("expected branch denied, got %v", err)
	}
	created, err := svc.Create(context.Background(), admin, CreateRequest{Name: "Registration", Prefix: " a ", DisplayOrder: 1})
	if err != nil || created.Prefix != "A" || created.BranchID != ygn {
		t.Fatalf("unexpected created service: %+v, err=%v", created, err)
	}
}
