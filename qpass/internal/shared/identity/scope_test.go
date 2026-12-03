package identity

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestBranchAndPermissions(t *testing.T) {
	yangon, mandalay := uuid.NewString(), uuid.NewString()
	operator := Principal{ActorType: "USER", Role: Operator, BranchID: yangon}
	if branch, err := operator.ResolveBranch(""); err != nil || branch != yangon {
		t.Fatal("assigned scope rejected")
	}
	if _, err := operator.ResolveBranch(mandalay); !errors.Is(err, ErrBranchAccess) {
		t.Fatal("cross-branch override accepted")
	}
	if operator.Allows("branch.manage") || !operator.Allows("ticket.operate") {
		t.Fatal("invalid operator permissions")
	}
	global := Principal{ActorType: "USER", Role: SuperAdmin}
	if branch, err := global.ResolveBranch(mandalay); err != nil || branch != mandalay {
		t.Fatal("global administrator cannot select a branch")
	}
	if _, err := global.ResolveBranch(""); !errors.Is(err, ErrBranchRequired) {
		t.Fatal("branch scope should be explicit")
	}
	tv := Principal{ActorType: "DEVICE", DeviceType: TV, BranchID: mandalay}
	if tv.Allows("ticket.create") || !tv.Allows("display.read") {
		t.Fatal("invalid display permissions")
	}
}
