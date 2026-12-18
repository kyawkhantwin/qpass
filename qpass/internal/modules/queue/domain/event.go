package domain

import (
	"encoding/json"
	"time"
)

type Event struct {
	BranchRevision int64           `json:"branch_revision,omitempty"`
	ID             string          `json:"id"`
	BranchID       string          `json:"branch_id"`
	TicketID       string          `json:"ticket_id"`
	CounterID      *string         `json:"counter_id,omitempty"`
	UserID         *string         `json:"user_id,omitempty"`
	DeviceID       *string         `json:"device_id,omitempty"`
	RequestID      string          `json:"request_id"`
	EventType      EventType       `json:"event_type"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}
