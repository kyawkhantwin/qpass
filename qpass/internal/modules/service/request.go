package service

type CreateRequest struct {
	BranchID     string  `json:"branch_id" validate:"omitempty,uuid"`
	Name         string  `json:"name" validate:"required,min=1,max=100"`
	NameMM       *string `json:"name_mm" validate:"omitempty,max=100"`
	Prefix       string  `json:"prefix" validate:"required,min=1,max=5"`
	DisplayOrder int     `json:"display_order" validate:"gte=0,lte=10000"`
}

type UpdateRequest struct {
	BranchID     string  `json:"branch_id" validate:"omitempty,uuid"`
	Name         *string `json:"name" validate:"omitempty,min=1,max=100"`
	NameMM       *string `json:"name_mm" validate:"omitempty,max=100"`
	Prefix       *string `json:"prefix" validate:"omitempty,min=1,max=5"`
	DisplayOrder *int    `json:"display_order" validate:"omitempty,gte=0,lte=10000"`
	Active       *bool   `json:"is_active"`
}
