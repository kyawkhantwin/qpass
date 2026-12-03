package branch

import (
	"context"
	"errors"
	"testing"
)

type fakeBranchRepo struct {
	branch Branch
	open   bool
}

func (f *fakeBranchRepo) List(context.Context, int, int) ([]Branch, int, error) {
	return []Branch{f.branch}, 1, nil
}
func (f *fakeBranchRepo) Get(context.Context, string) (Branch, error) { return f.branch, nil }
func (f *fakeBranchRepo) Create(_ context.Context, c Change) (Branch, error) {
	return Branch{ID: "b1", Code: *c.Code, Name: *c.Name, Timezone: *c.Timezone, Active: true}, nil
}
func (f *fakeBranchRepo) Update(_ context.Context, id string, c Change) (Branch, error) {
	return Branch{ID: id, Code: *c.Code, Name: f.branch.Name, Timezone: f.branch.Timezone, Active: true}, nil
}
func (f *fakeBranchRepo) WithinTransaction(_ context.Context, fn func(StatusRepository) error) error {
	return fn(f)
}
func (f *fakeBranchRepo) Lock(context.Context, string) (Branch, error) { return f.branch, nil }
func (f *fakeBranchRepo) HasOpenOperations(context.Context, string) (bool, error) {
	return f.open, nil
}
func (f *fakeBranchRepo) SetStatus(_ context.Context, _ string, active bool) (Branch, error) {
	f.branch.Active = active
	return f.branch, nil
}

func TestBranchService(t *testing.T) {
	repo := &fakeBranchRepo{branch: Branch{ID: "b1", Code: "YGN", Name: "Yangon", Timezone: "Asia/Yangon", Active: true}}
	svc := Service{Repo: repo}

	code, name, tz := " ygn ", " Yangon ", "Asia/Yangon"
	created, err := svc.Create(context.Background(), Change{Code: &code, Name: &name, Timezone: &tz})
	if err != nil || created.Code != "YGN" || created.Name != "Yangon" {
		t.Fatalf("create failed: %+v, err=%v", created, err)
	}

	badTZ := "Local"
	if _, err := svc.Create(context.Background(), Change{Code: &code, Name: &name, Timezone: &badTZ}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid for Local timezone, got %v", err)
	}

	repo.open = true
	if _, err := svc.SetStatus(context.Background(), "b1", false); !errors.Is(err, ErrActiveOperations) {
		t.Fatalf("expected ErrActiveOperations, got %v", err)
	}

	repo.open = false
	updated, err := svc.SetStatus(context.Background(), "b1", false)
	if err != nil || updated.Active {
		t.Fatalf("expected deactivated branch, got %+v, err=%v", updated, err)
	}
}
