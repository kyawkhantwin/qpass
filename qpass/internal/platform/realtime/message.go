package realtime

import (
	"encoding/json"
	"time"
)

func OperationsRoom(branchID string) string {
	return "branch:" + branchID + ":operations"
}

func DisplayRoom(branchID string) string {
	return "branch:" + branchID + ":display"
}

type Message struct {
	Version    int             `json:"version"`
	EventID    string          `json:"event_id"`
	Type       string          `json:"type"`
	BranchID   string          `json:"branch_id"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}
