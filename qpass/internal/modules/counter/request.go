package counter

type CreateRequest struct {
	BranchID string `json:"branch_id" validate:"omitempty,uuid"`
	Code     string `json:"code" validate:"required,min=1,max=20"`
	Name     string `json:"name" validate:"required,min=1,max=100"`
}

type UpdateRequest struct {
	BranchID string  `json:"branch_id" validate:"omitempty,uuid"`
	Code     *string `json:"code" validate:"omitempty,min=1,max=20"`
	Name     *string `json:"name" validate:"omitempty,min=1,max=100"`
	Active   *bool   `json:"is_active"`
}

type SetServicesRequest struct {
	BranchID   string   `json:"branch_id" validate:"omitempty,uuid"`
	ServiceIDs []string `json:"service_ids" validate:"required,max=100,dive,uuid"`
}

type SetOperatorRequest struct {
	BranchID string  `json:"branch_id" validate:"omitempty,uuid"`
	UserID   *string `json:"user_id" validate:"omitempty,uuid"`
}
