package counter

import "time"

const (
	StatusClosed = "CLOSED"
	StatusOpen   = "OPEN"
	StatusPaused = "PAUSED"
)

type ServiceSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameMM string `json:"name_mm,omitempty"`
	Prefix string `json:"prefix"`
	Active bool   `json:"is_active"`
}

type Counter struct {
	ID         string           `json:"id"`
	BranchID   string           `json:"branch_id"`
	UserID     *string          `json:"user_id"`
	Code       string           `json:"code"`
	Name       string           `json:"name"`
	Status     string           `json:"status"`
	Active     bool             `json:"is_active"`
	ServiceIDs []string         `json:"service_ids"`
	Services   []ServiceSummary `json:"services,omitempty"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`
}

type CreateInput struct {
	BranchID string
	Code     string
	Name     string
}

type UpdateInput struct {
	Code   *string
	Name   *string
	Active *bool
}

type OperatorCandidate struct {
	ID       string
	BranchID *string
	Role     string
	Active   bool
}
