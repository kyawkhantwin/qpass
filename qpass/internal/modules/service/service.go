package service

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

var prefixPattern = regexp.MustCompile(`^[A-Z]{1,5}$`)

type Service struct {
	Repo Repository
}

func (s Service) List(ctx context.Context, actor identity.Principal, requestedBranch string, activeOnly bool, limit, offset int) ([]QueueService, int, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return nil, 0, err
	}
	if activeOnly {
		exists, active, err := s.Repo.BranchActive(ctx, branchID)
		if err != nil {
			return nil, 0, err
		}
		if !exists {
			return nil, 0, apperror.NotFound("Branch not found.")
		}
		if !active {
			return nil, 0, apperror.Conflict("BRANCH_INACTIVE", "Branch is inactive.")
		}
	}
	return s.Repo.List(ctx, branchID, activeOnly, limit, offset)
}

func (s Service) Get(ctx context.Context, actor identity.Principal, requestedBranch, id string) (QueueService, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return QueueService{}, err
	}
	return s.Repo.Get(ctx, branchID, id)
}

func (s Service) Create(ctx context.Context, actor identity.Principal, req CreateRequest) (QueueService, error) {
	branchID, err := resolveBranch(actor, req.BranchID)
	if err != nil {
		return QueueService{}, err
	}
	name, ok := normalizeName(req.Name)
	if !ok {
		return QueueService{}, apperror.Validation("Invalid service name.", apperror.FieldError{
			Field: "name", Code: "INVALID_NAME", Message: "name must be 1-100 characters.",
		})
	}
	var nameMM *string
	if req.NameMM != nil {
		trimmed := strings.TrimSpace(*req.NameMM)
		if strings.ContainsRune(trimmed, 0) || utf8.RuneCountInString(trimmed) > 100 {
			return QueueService{}, apperror.Validation("Invalid Myanmar name.", apperror.FieldError{
				Field: "name_mm", Code: "INVALID_NAME_MM", Message: "name_mm must be at most 100 characters.",
			})
		}
		if trimmed != "" {
			nameMM = &trimmed
		}
	}
	prefix := strings.ToUpper(strings.TrimSpace(req.Prefix))
	if !prefixPattern.MatchString(prefix) {
		return QueueService{}, apperror.Validation("Invalid service prefix.", apperror.FieldError{
			Field: "prefix", Code: "INVALID_PREFIX", Message: "prefix must be 1 to 5 uppercase letters.",
		})
	}
	if req.DisplayOrder < 0 || req.DisplayOrder > 10000 {
		return QueueService{}, apperror.Validation("Invalid display_order.", apperror.FieldError{
			Field: "display_order", Code: "INVALID_DISPLAY_ORDER", Message: "display_order must be between 0 and 10000.",
		})
	}
	return s.Repo.Create(ctx, CreateInput{
		BranchID:     branchID,
		Name:         name,
		NameMM:       nameMM,
		Prefix:       prefix,
		DisplayOrder: req.DisplayOrder,
	})
}

func (s Service) Update(ctx context.Context, actor identity.Principal, requestedBranch, id string, req UpdateRequest) (QueueService, error) {
	if req.BranchID != "" {
		requestedBranch = req.BranchID
	}
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return QueueService{}, err
	}
	if req.Name == nil && req.NameMM == nil && req.Prefix == nil && req.DisplayOrder == nil && req.Active == nil {
		return QueueService{}, apperror.Validation("At least one field must be provided for update.")
	}
	var input UpdateInput
	if req.Name != nil {
		name, ok := normalizeName(*req.Name)
		if !ok {
			return QueueService{}, apperror.Validation("Invalid service name.", apperror.FieldError{
				Field: "name", Code: "INVALID_NAME", Message: "name must be 1-100 characters.",
			})
		}
		input.Name = &name
	}
	if req.NameMM != nil {
		trimmed := strings.TrimSpace(*req.NameMM)
		if strings.ContainsRune(trimmed, 0) || utf8.RuneCountInString(trimmed) > 100 {
			return QueueService{}, apperror.Validation("Invalid Myanmar name.", apperror.FieldError{
				Field: "name_mm", Code: "INVALID_NAME_MM", Message: "name_mm must be at most 100 characters.",
			})
		}
		if trimmed == "" {
			input.ClearNameMM = true
		} else {
			input.NameMM = &trimmed
		}
	}
	if req.Prefix != nil {
		prefix := strings.ToUpper(strings.TrimSpace(*req.Prefix))
		if !prefixPattern.MatchString(prefix) {
			return QueueService{}, apperror.Validation("Invalid service prefix.", apperror.FieldError{
				Field: "prefix", Code: "INVALID_PREFIX", Message: "prefix must be 1 to 5 uppercase letters.",
			})
		}
		input.Prefix = &prefix
	}
	if req.DisplayOrder != nil {
		if *req.DisplayOrder < 0 || *req.DisplayOrder > 10000 {
			return QueueService{}, apperror.Validation("Invalid display_order.", apperror.FieldError{
				Field: "display_order", Code: "INVALID_DISPLAY_ORDER", Message: "display_order must be between 0 and 10000.",
			})
		}
		input.DisplayOrder = req.DisplayOrder
	}
	input.Active = req.Active
	return s.Repo.Update(ctx, branchID, id, input)
}

func normalizeName(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) || utf8.RuneCountInString(trimmed) > 100 {
		return "", false
	}
	return trimmed, true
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
