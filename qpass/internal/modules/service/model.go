package service

import "time"

type QueueService struct {
	ID               string    `json:"id"`
	BranchID         string    `json:"branch_id"`
	Name             string    `json:"name"`
	NameMM           *string   `json:"name_mm,omitempty"`
	Prefix           string    `json:"prefix"`
	DisplayOrder     int       `json:"display_order"`
	Active           bool      `json:"is_active"`
	LastNumber       int       `json:"last_number"`
	LastSequenceDate *string   `json:"last_sequence_date,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type CreateInput struct {
	BranchID     string
	Name         string
	NameMM       *string
	Prefix       string
	DisplayOrder int
}

type UpdateInput struct {
	Name         *string
	NameMM       *string
	ClearNameMM  bool
	Prefix       *string
	DisplayOrder *int
	Active       *bool
}
