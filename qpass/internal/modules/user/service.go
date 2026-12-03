package user

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"qpass/internal/platform/security"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,63}$`)

type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
}

type Service struct {
	Repo      Repository
	Passwords PasswordHasher
}

func (s Service) List(ctx context.Context, actor identity.Principal, requestedBranch string, limit, offset int) ([]User, int, error) {
	if actor.Role == identity.SuperAdmin {
		if requestedBranch == "" {
			return s.Repo.List(ctx, nil, limit, offset)
		}
		id, err := parseStrictUUID(requestedBranch)
		if err != nil {
			return nil, 0, apperror.Validation("branch_id must be a valid UUID.", apperror.FieldError{Field: "branch_id", Code: "INVALID_UUID", Message: "branch_id must be a valid UUID."})
		}
		return s.Repo.List(ctx, &id, limit, offset)
	}
	branchID, err := actor.ResolveBranch(requestedBranch)
	if err != nil {
		return nil, 0, mapScopeError(err)
	}
	return s.Repo.List(ctx, &branchID, limit, offset)
}

func (s Service) Get(ctx context.Context, actor identity.Principal, id string) (User, error) {
	if actor.Role == identity.SuperAdmin {
		return s.Repo.Get(ctx, id, nil)
	}
	branchID, err := actor.ResolveBranch("")
	if err != nil {
		return User{}, mapScopeError(err)
	}
	return s.Repo.Get(ctx, id, &branchID)
}

func (s Service) Create(ctx context.Context, actor identity.Principal, req CreateRequest) (User, error) {
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if !usernamePattern.MatchString(username) {
		return User{}, apperror.Validation("Invalid username format.", apperror.FieldError{
			Field: "username", Code: "INVALID_USERNAME",
			Message: "username must be 3-64 lowercase alphanumeric, '.', '_' or '-' characters.",
		})
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" || strings.ContainsRune(displayName, 0) || utf8.RuneCountInString(displayName) > 100 {
		return User{}, apperror.Validation("Invalid display name.", apperror.FieldError{
			Field: "display_name", Code: "INVALID_DISPLAY_NAME",
			Message: "display_name must be 1-100 characters.",
		})
	}
	if !security.ValidPassword(req.Password) {
		return User{}, apperror.Validation("Invalid password.", apperror.FieldError{
			Field: "password", Code: "WEAK_PASSWORD",
			Message: "password must contain 12 to 128 characters.",
		})
	}
	role := strings.ToUpper(strings.TrimSpace(req.Role))
	branchID, err := resolveCreateRoleAndBranch(actor, role, req.BranchID)
	if err != nil {
		return User{}, err
	}
	hash, err := s.Passwords.Hash(ctx, req.Password)
	if err != nil {
		return User{}, err
	}
	return s.Repo.Create(ctx, CreateInput{
		Username:     username,
		DisplayName:  displayName,
		PasswordHash: hash,
		Role:         role,
		BranchID:     branchID,
	})
}

func (s Service) Update(ctx context.Context, actor identity.Principal, id string, req UpdateRequest) (User, error) {
	if req.DisplayName == nil && req.Role == nil && req.BranchID == nil && req.Active == nil && req.Password == nil {
		return User{}, apperror.Validation("At least one field must be provided for update.")
	}

	var update UpdateInput
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > 100 {
			return User{}, apperror.Validation("Invalid display name.", apperror.FieldError{
				Field: "display_name", Code: "INVALID_DISPLAY_NAME", Message: "display_name must be 1-100 characters.",
			})
		}
		update.DisplayName = &name
	}
	if req.Password != nil {
		if !security.ValidPassword(*req.Password) {
			return User{}, apperror.Validation("Invalid password.", apperror.FieldError{
				Field: "password", Code: "WEAK_PASSWORD", Message: "password must contain 12 to 128 characters.",
			})
		}
		hash, err := s.Passwords.Hash(ctx, *req.Password)
		if err != nil {
			return User{}, err
		}
		update.PasswordHash = &hash
		update.IncrementTokenVer = true
	}
	if req.Active != nil {
		if id == actor.Subject && !*req.Active {
			return User{}, apperror.Conflict("SELF_DEACTIVATION_FORBIDDEN", "Cannot deactivate your own account.")
		}
		update.Active = req.Active
		if !*req.Active {
			update.IncrementTokenVer = true
		}
	}

	var updated User
	err := s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		current, err := tx.Lock(ctx, id)
		if err != nil {
			return err
		}
		if actor.Role != identity.SuperAdmin {
			if current.BranchID == nil || *current.BranchID != actor.BranchID {
				return apperror.NotFound("User not found.")
			}
			if current.Role != identity.Operator {
				return apperror.Forbidden("Branch administrators can only manage operator accounts.")
			}
			if req.Role != nil && strings.ToUpper(strings.TrimSpace(*req.Role)) != identity.Operator {
				return apperror.Forbidden("Only a super administrator can assign administrative roles.")
			}
			if req.BranchID != nil && *req.BranchID != actor.BranchID {
				return apperror.BranchDenied("Cannot move user to another branch.")
			}
		}

		nextRole := current.Role
		if req.Role != nil {
			nextRole = strings.ToUpper(strings.TrimSpace(*req.Role))
			switch nextRole {
			case identity.SuperAdmin, identity.Admin, identity.Operator:
			default:
				return apperror.Validation("Invalid role.", apperror.FieldError{Field: "role", Code: "INVALID_ROLE", Message: "role must be SUPER_ADMIN, ADMIN, or OPERATOR."})
			}
			if id == actor.Subject && nextRole != current.Role {
				return apperror.Conflict("SELF_ROLE_CHANGE_FORBIDDEN", "Cannot change your own role.")
			}
			if nextRole != current.Role {
				update.Role = &nextRole
				update.IncrementTokenVer = true
			}
		}

		nextBranch := current.BranchID
		if req.BranchID != nil {
			trimmed := strings.TrimSpace(*req.BranchID)
			if trimmed == "" {
				nextBranch = nil
			} else {
				parsed, err := parseStrictUUID(trimmed)
				if err != nil {
					return apperror.Validation("Invalid branch_id.", apperror.FieldError{Field: "branch_id", Code: "INVALID_UUID", Message: "branch_id must be a valid UUID."})
				}
				nextBranch = &parsed
			}
		}
		if nextRole == identity.SuperAdmin {
			if nextBranch != nil && req.BranchID != nil && *req.BranchID != "" {
				return apperror.Validation("Super administrators cannot belong to a branch.")
			}
			if current.BranchID != nil {
				update.ClearBranchID = true
				update.IncrementTokenVer = true
			}
			nextBranch = nil
		} else {
			if nextBranch == nil {
				return apperror.Validation("Non-global roles require a branch_id.", apperror.FieldError{
					Field: "branch_id", Code: "REQUIRED", Message: "branch_id is required for ADMIN and OPERATOR roles.",
				})
			}
			if current.BranchID == nil || *current.BranchID != *nextBranch {
				exists, active, err := tx.BranchExistsAndActive(ctx, *nextBranch)
				if err != nil {
					return err
				}
				if !exists {
					return apperror.NotFound("Branch not found.")
				}
				if !active {
					return apperror.Conflict("BRANCH_INACTIVE", "Cannot assign user to an inactive branch.")
				}
				update.BranchID = nextBranch
				update.IncrementTokenVer = true
			}
		}

		sensitiveCounterChange := (update.Role != nil && *update.Role != identity.Operator) ||
			update.ClearBranchID || update.BranchID != nil || (update.Active != nil && !*update.Active)
		if sensitiveCounterChange {
			assigned, openOrBusy, err := tx.HasCounterAssignment(ctx, id)
			if err != nil {
				return err
			}
			if openOrBusy {
				return apperror.Conflict("COUNTER_BUSY", "Close counter and complete active tickets before modifying operator assignment eligibility.")
			}
			if assigned {
				return apperror.Conflict("USER_ASSIGNED_TO_COUNTER", "Unassign user from counter before changing role, branch, or active status.")
			}
		}

		updated, err = tx.Update(ctx, id, update)
		return err
	})
	return updated, err
}

func resolveCreateRoleAndBranch(actor identity.Principal, role string, rawBranch *string) (*string, error) {
	switch role {
	case identity.SuperAdmin, identity.Admin, identity.Operator:
	default:
		return nil, apperror.Validation("Invalid role.", apperror.FieldError{Field: "role", Code: "INVALID_ROLE", Message: "role must be SUPER_ADMIN, ADMIN, or OPERATOR."})
	}
	if actor.Role != identity.SuperAdmin {
		if role != identity.Operator {
			return nil, apperror.Forbidden("Branch administrators can only create operator accounts.")
		}
		requested := ""
		if rawBranch != nil {
			requested = strings.TrimSpace(*rawBranch)
		}
		branchID, err := actor.ResolveBranch(requested)
		if err != nil {
			return nil, mapScopeError(err)
		}
		return &branchID, nil
	}
	if role == identity.SuperAdmin {
		if rawBranch != nil && strings.TrimSpace(*rawBranch) != "" {
			return nil, apperror.Validation("Super administrators cannot belong to a branch.")
		}
		return nil, nil
	}
	if rawBranch == nil || strings.TrimSpace(*rawBranch) == "" {
		return nil, apperror.Validation("branch_id is required.", apperror.FieldError{Field: "branch_id", Code: "REQUIRED", Message: "branch_id is required."})
	}
	branchID, err := parseStrictUUID(strings.TrimSpace(*rawBranch))
	if err != nil {
		return nil, apperror.Validation("Invalid branch_id.", apperror.FieldError{Field: "branch_id", Code: "INVALID_UUID", Message: "branch_id must be a valid UUID."})
	}
	return &branchID, nil
}

func parseStrictUUID(raw string) (string, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || len(raw) != 36 || id.String() != raw {
		return "", apperror.Validation("Invalid UUID.")
	}
	return id.String(), nil
}

func mapScopeError(err error) error {
	if err == identity.ErrBranchAccess {
		return apperror.BranchDenied("Branch access denied.")
	}
	return apperror.Validation("A valid branch_id is required.")
}
