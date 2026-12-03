package user

import "time"

// User represents a staff account without sensitive credential fields.
type User struct {
	ID           string    `json:"id"`
	BranchID     *string   `json:"branch_id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"display_name"`
	Role         string    `json:"role"`
	Active       bool      `json:"is_active"`
	TokenVersion int       `json:"token_version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CreateInput holds validated parameters for creating a staff account.
type CreateInput struct {
	Username     string
	DisplayName  string
	PasswordHash string
	Role         string
	BranchID     *string
}

// UpdateInput holds optional fields for updating a staff account.
type UpdateInput struct {
	DisplayName       *string
	Role              *string
	BranchID          *string
	ClearBranchID     bool
	Active            *bool
	PasswordHash      *string
	IncrementTokenVer bool
}
