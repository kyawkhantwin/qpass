package branch

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid branch fields")
var ErrActiveOperations = errors.New("branch has unresolved operations")
var ErrNotFound = errors.New("branch not found")
var ErrDuplicate = errors.New("branch code already exists")

var codePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,19}$`)

type Branch struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Active   bool   `json:"is_active"`
}

type Change struct {
	Code     *string `json:"code,omitempty"`
	Name     *string `json:"name,omitempty"`
	Timezone *string `json:"timezone,omitempty"`
}

type Repository interface {
	List(context.Context, int, int) ([]Branch, int, error)
	Get(context.Context, string) (Branch, error)
	Create(context.Context, Change) (Branch, error)
	Update(context.Context, string, Change) (Branch, error)
	WithinTransaction(context.Context, func(StatusRepository) error) error
}

type StatusRepository interface {
	Lock(context.Context, string) (Branch, error)
	HasOpenOperations(context.Context, string) (bool, error)
	SetStatus(context.Context, string, bool) (Branch, error)
}

type Service struct{ Repo Repository }

func (s Service) Create(ctx context.Context, c Change) (Branch, error) {
	if c.Code == nil || c.Name == nil || c.Timezone == nil || !normalize(c) {
		return Branch{}, ErrInvalid
	}
	return s.Repo.Create(ctx, c)
}

func (s Service) Update(ctx context.Context, id string, c Change) (Branch, error) {
	if (c.Code == nil && c.Name == nil && c.Timezone == nil) || !normalize(c) {
		return Branch{}, ErrInvalid
	}
	return s.Repo.Update(ctx, id, c)
}

func normalize(c Change) bool {
	if c.Code != nil {
		*c.Code = strings.ToUpper(strings.TrimSpace(*c.Code))
		if !codePattern.MatchString(*c.Code) {
			return false
		}
	}
	if c.Name != nil {
		*c.Name = strings.TrimSpace(*c.Name)
		if *c.Name == "" || strings.ContainsRune(*c.Name, 0) || utf8.RuneCountInString(*c.Name) > 100 {
			return false
		}
	}
	if c.Timezone != nil {
		if *c.Timezone == "" || *c.Timezone == "Local" || len(*c.Timezone) > 100 {
			return false
		}
		if _, err := time.LoadLocation(*c.Timezone); err != nil {
			return false
		}
	}
	return true
}

func (s Service) SetStatus(ctx context.Context, id string, active bool) (Branch, error) {
	var result Branch
	err := s.Repo.WithinTransaction(ctx, func(tx StatusRepository) error {
		b, err := tx.Lock(ctx, id)
		if err != nil {
			return err
		}
		if b.Active == active {
			result = b
			return nil
		}
		if !active {
			open, err := tx.HasOpenOperations(ctx, id)
			if err != nil {
				return err
			}
			if open {
				return ErrActiveOperations
			}
		}
		result, err = tx.SetStatus(ctx, id, active)
		return err
	})
	return result, err
}
