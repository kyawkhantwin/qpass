package identity

import (
	"errors"

	"github.com/google/uuid"
)

var ErrBranchAccess = errors.New("branch access denied")
var ErrBranchRequired = errors.New("a valid branch ID is required")

// ResolveBranch uses the authenticated assignment for staff and devices.
// A global administrator supplies a branch for branch-specific operations.
func (p Principal) ResolveBranch(selected string) (string, error) {
	if p.ActorType == "USER" && p.Role == SuperAdmin {
		id, err := uuid.Parse(selected)
		if err != nil || id == uuid.Nil || selected != id.String() {
			return "", ErrBranchRequired
		}
		return selected, nil
	}
	if p.BranchID == "" || (selected != "" && selected != p.BranchID) {
		return "", ErrBranchAccess
	}
	return p.BranchID, nil
}
