package domain

import (
	"testing"
	"time"
)

func TestNextStatus(t *testing.T) {
	valid := []struct {
		current TicketStatus
		action  Action
		want    TicketStatus
	}{
		{StatusWaiting, ActionCall, StatusCalled},
		{StatusWaiting, ActionCancel, StatusCancelled},
		{StatusWaiting, ActionTransfer, StatusWaiting},
		{StatusCalled, ActionRecall, StatusCalled},
		{StatusCalled, ActionStart, StatusServing},
		{StatusCalled, ActionSkip, StatusSkipped},
		{StatusCalled, ActionCancel, StatusCancelled},
		{StatusCalled, ActionTransfer, StatusWaiting},
		{StatusServing, ActionComplete, StatusCompleted},
		{StatusServing, ActionCancel, StatusCancelled},
		{StatusServing, ActionTransfer, StatusWaiting},
		{StatusSkipped, ActionRequeue, StatusWaiting},
		{StatusSkipped, ActionCancel, StatusCancelled},
	}
	for _, tc := range valid {
		got, ok := NextStatus(tc.current, tc.action)
		if !ok || got != tc.want {
			t.Fatalf("NextStatus(%s, %s) = (%s, %v), want (%s, true)", tc.current, tc.action, got, ok, tc.want)
		}
	}

	invalid := []struct {
		current TicketStatus
		action  Action
	}{
		{StatusWaiting, ActionStart},
		{StatusWaiting, ActionComplete},
		{StatusWaiting, ActionSkip},
		{StatusWaiting, ActionRecall},
		{StatusWaiting, ActionRequeue},
		{StatusCalled, ActionCall},
		{StatusCalled, ActionComplete},
		{StatusCalled, ActionRequeue},
		{StatusServing, ActionCall},
		{StatusServing, ActionRecall},
		{StatusServing, ActionStart},
		{StatusServing, ActionSkip},
		{StatusSkipped, ActionCall},
		{StatusSkipped, ActionStart},
		{StatusSkipped, ActionComplete},
		{StatusSkipped, ActionTransfer},
		{StatusCompleted, ActionCall},
		{StatusCompleted, ActionCancel},
		{StatusCompleted, ActionTransfer},
		{StatusCancelled, ActionCall},
		{StatusCancelled, ActionRequeue},
	}
	for _, tc := range invalid {
		if got, ok := NextStatus(tc.current, tc.action); ok {
			t.Fatalf("NextStatus(%s, %s) unexpectedly succeeded with %s", tc.current, tc.action, got)
		}
	}
}

func TestFormatTicketNumberAndBusinessDate(t *testing.T) {
	if got := FormatTicketNumber("T", 1); got != "T-0001" {
		t.Fatalf("FormatTicketNumber = %s, want T-0001", got)
	}
	if got := FormatTicketNumber("VIP", 1042); got != "VIP-1042" {
		t.Fatalf("FormatTicketNumber = %s, want VIP-1042", got)
	}
	// 2026-12-03 18:00 UTC is 2026-12-04 00:30 in Asia/Yangon (+06:30).
	now := time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
	date, err := BusinessDate(now, "Asia/Yangon")
	if err != nil {
		t.Fatal(err)
	}
	if date != "2026-12-04" {
		t.Fatalf("BusinessDate = %s, want 2026-12-04", date)
	}
}
