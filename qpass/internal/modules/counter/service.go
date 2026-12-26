package counter

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

var codePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{0,19}$`)

type Service struct {
	Repo Repository
}

func (s Service) List(ctx context.Context, actor identity.Principal, requestedBranch string, limit, offset int) ([]Counter, int, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return nil, 0, err
	}
	return s.Repo.List(ctx, branchID, limit, offset)
}

func (s Service) Get(ctx context.Context, actor identity.Principal, requestedBranch, id string) (Counter, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return Counter{}, err
	}
	return s.Repo.Get(ctx, branchID, id)
}

func (s Service) Create(ctx context.Context, actor identity.Principal, req CreateRequest) (Counter, error) {
	branchID, err := resolveBranch(actor, req.BranchID)
	if err != nil {
		return Counter{}, err
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if !codePattern.MatchString(code) {
		return Counter{}, apperror.Validation("Invalid counter code.", apperror.FieldError{
			Field: "code", Code: "INVALID_CODE", Message: "code must be 1-20 uppercase alphanumeric, '_' or '-' characters.",
		})
	}
	name, ok := normalizeName(req.Name)
	if !ok {
		return Counter{}, apperror.Validation("Invalid counter name.", apperror.FieldError{
			Field: "name", Code: "INVALID_NAME", Message: "name must be 1-100 characters.",
		})
	}
	return s.Repo.Create(ctx, CreateInput{
		BranchID: branchID,
		Code:     code,
		Name:     name,
	})
}

func (s Service) Update(ctx context.Context, actor identity.Principal, requestedBranch, id string, req UpdateRequest) (Counter, error) {
	if req.BranchID != "" {
		requestedBranch = req.BranchID
	}
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return Counter{}, err
	}
	if req.Code == nil && req.Name == nil && req.Active == nil {
		return Counter{}, apperror.Validation("At least one field must be provided for update.")
	}
	var input UpdateInput
	if req.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*req.Code))
		if !codePattern.MatchString(code) {
			return Counter{}, apperror.Validation("Invalid counter code.", apperror.FieldError{
				Field: "code", Code: "INVALID_CODE", Message: "code must be 1-20 uppercase alphanumeric, '_' or '-' characters.",
			})
		}
		input.Code = &code
	}
	if req.Name != nil {
		name, ok := normalizeName(*req.Name)
		if !ok {
			return Counter{}, apperror.Validation("Invalid counter name.", apperror.FieldError{
				Field: "name", Code: "INVALID_NAME", Message: "name must be 1-100 characters.",
			})
		}
		input.Name = &name
	}
	input.Active = req.Active

	var updated Counter
	err = s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		current, err := tx.Lock(ctx, branchID, id)
		if err != nil {
			return err
		}
		if input.Active != nil && !*input.Active {
			if current.Status != StatusClosed {
				return apperror.Conflict("COUNTER_NOT_CLOSED", "Close the counter before deactivating it.")
			}
			busy, err := tx.HasActiveTicket(ctx, branchID, id)
			if err != nil {
				return err
			}
			if busy {
				return apperror.Conflict("COUNTER_BUSY", "Complete or cancel active tickets before deactivating the counter.")
			}
		}
		updated, err = tx.Update(ctx, branchID, id, input)
		return err
	})
	return updated, err
}

func (s Service) SetServices(ctx context.Context, actor identity.Principal, requestedBranch, id string, req SetServicesRequest) (Counter, error) {
	if req.BranchID != "" {
		requestedBranch = req.BranchID
	}
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return Counter{}, err
	}
	unique := make([]string, 0, len(req.ServiceIDs))
	seen := make(map[string]struct{}, len(req.ServiceIDs))
	for _, raw := range req.ServiceIDs {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil || len(raw) != 36 || parsed.String() != raw {
			return Counter{}, apperror.Validation("All service_ids must be valid UUIDs.", apperror.FieldError{
				Field: "service_ids", Code: "INVALID_UUID", Message: "Each service_id must be a valid UUID.",
			})
		}
		sID := parsed.String()
		if _, ok := seen[sID]; !ok {
			seen[sID] = struct{}{}
			unique = append(unique, sID)
		}
	}

	var updated Counter
	err = s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		if _, err := tx.Lock(ctx, branchID, id); err != nil {
			return err
		}
		count, err := tx.CountValidBranchServices(ctx, branchID, unique)
		if err != nil {
			return err
		}
		if count != len(unique) {
			return apperror.Validation("One or more service_ids do not belong to this branch.")
		}
		if err := tx.ReplaceServices(ctx, branchID, id, unique); err != nil {
			return err
		}
		updated, err = tx.GetWithServices(ctx, branchID, id)
		return err
	})
	return updated, err
}

func (s Service) SetOperator(ctx context.Context, actor identity.Principal, requestedBranch, id string, req SetOperatorRequest) (Counter, error) {
	if req.BranchID != "" {
		requestedBranch = req.BranchID
	}
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return Counter{}, err
	}
	var userID *string
	if req.UserID != nil && strings.TrimSpace(*req.UserID) != "" {
		raw := strings.TrimSpace(*req.UserID)
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil || len(raw) != 36 || parsed.String() != raw {
			return Counter{}, apperror.Validation("user_id must be a valid UUID.", apperror.FieldError{
				Field: "user_id", Code: "INVALID_UUID", Message: "user_id must be a valid UUID.",
			})
		}
		val := parsed.String()
		userID = &val
	}

	var updated Counter
	err = s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		current, err := tx.Lock(ctx, branchID, id)
		if err != nil {
			return err
		}
		if current.Status != StatusClosed {
			return apperror.Conflict("COUNTER_NOT_CLOSED", "Close the counter before changing its assigned operator.")
		}
		busy, err := tx.HasActiveTicket(ctx, branchID, id)
		if err != nil {
			return err
		}
		if busy {
			return apperror.Conflict("COUNTER_BUSY", "Complete or cancel active tickets before reassigning operator.")
		}
		if userID != nil {
			candidate, err := tx.LockOperator(ctx, *userID)
			if err != nil {
				return err
			}
			if candidate.BranchID == nil || *candidate.BranchID != branchID {
				return apperror.BranchDenied("Operator does not belong to this branch.")
			}
			if candidate.Role != identity.Operator {
				return apperror.Validation("Only users with OPERATOR role can be assigned to a counter.")
			}
			if !candidate.Active {
				return apperror.Conflict("USER_INACTIVE", "Cannot assign an inactive operator to a counter.")
			}
		}
		updated, err = tx.SetOperator(ctx, branchID, id, userID)
		return err
	})
	return updated, err
}

func (s Service) MyCounter(ctx context.Context, actor identity.Principal) (Counter, error) {
	branchID, err := actor.ResolveBranch("")
	if err != nil {
		return Counter{}, apperror.BranchDenied("Branch access denied.")
	}
	return s.Repo.GetByOperator(ctx, branchID, actor.Subject)
}

func (s Service) Open(ctx context.Context, actor identity.Principal) (Counter, error) {
	return s.transitionOperatorCounter(ctx, actor, func(tx TxRepository, c Counter) (string, error) {
		if !c.Active {
			return "", apperror.Conflict("COUNTER_INACTIVE", "Counter is deactivated.")
		}
		exists, active, err := tx.BranchActive(ctx, c.BranchID)
		if err != nil {
			return "", err
		}
		if !exists || !active {
			return "", apperror.Conflict("BRANCH_INACTIVE", "Branch is inactive.")
		}
		switch c.Status {
		case StatusClosed:
			return StatusOpen, nil
		case StatusOpen:
			return StatusOpen, nil
		default:
			return "", apperror.Conflict("INVALID_COUNTER_TRANSITION", "Resume a paused counter instead of opening it.")
		}
	})
}

func (s Service) Close(ctx context.Context, actor identity.Principal) (Counter, error) {
	return s.transitionOperatorCounter(ctx, actor, func(tx TxRepository, c Counter) (string, error) {
		if c.Status == StatusClosed {
			return StatusClosed, nil
		}
		busy, err := tx.HasActiveTicket(ctx, c.BranchID, c.ID)
		if err != nil {
			return "", err
		}
		if busy {
			return "", apperror.Conflict("COUNTER_BUSY", "Complete, skip, or transfer the active ticket before closing the counter.")
		}
		return StatusClosed, nil
	})
}

func (s Service) Pause(ctx context.Context, actor identity.Principal) (Counter, error) {
	return s.transitionOperatorCounter(ctx, actor, func(_ TxRepository, c Counter) (string, error) {
		if c.Status != StatusOpen {
			return "", apperror.Conflict("INVALID_COUNTER_TRANSITION", "Only an open counter can be paused.")
		}
		return StatusPaused, nil
	})
}

func (s Service) Resume(ctx context.Context, actor identity.Principal) (Counter, error) {
	return s.transitionOperatorCounter(ctx, actor, func(_ TxRepository, c Counter) (string, error) {
		if c.Status != StatusPaused {
			return "", apperror.Conflict("INVALID_COUNTER_TRANSITION", "Only a paused counter can be resumed.")
		}
		return StatusOpen, nil
	})
}

func (s Service) transitionOperatorCounter(ctx context.Context, actor identity.Principal, decide func(TxRepository, Counter) (string, error)) (Counter, error) {
	branchID, err := actor.ResolveBranch("")
	if err != nil {
		return Counter{}, apperror.BranchDenied("Branch access denied.")
	}
	var updated Counter
	err = s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		current, err := tx.LockByOperator(ctx, branchID, actor.Subject)
		if err != nil {
			return err
		}
		nextStatus, err := decide(tx, current)
		if err != nil {
			return err
		}
		if nextStatus == current.Status {
			updated, err = tx.GetWithServices(ctx, branchID, current.ID)
			return err
		}
		updated, err = tx.UpdateStatus(ctx, branchID, current.ID, current.Status, nextStatus)
		return err
	})
	return updated, err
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
