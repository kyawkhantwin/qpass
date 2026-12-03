package user

type CreateRequest struct {
	Username    string  `json:"username" validate:"required,min=3,max=64"`
	DisplayName string  `json:"display_name" validate:"required,min=1,max=100"`
	Password    string  `json:"password" validate:"required,min=12,max=128"`
	Role        string  `json:"role" validate:"required,oneof=SUPER_ADMIN ADMIN OPERATOR"`
	BranchID    *string `json:"branch_id" validate:"omitempty,uuid"`
}

type UpdateRequest struct {
	DisplayName *string `json:"display_name" validate:"omitempty,min=1,max=100"`
	Role        *string `json:"role" validate:"omitempty,oneof=SUPER_ADMIN ADMIN OPERATOR"`
	BranchID    *string `json:"branch_id"`
	Active      *bool   `json:"is_active"`
	Password    *string `json:"password" validate:"omitempty,min=12,max=128"`
}
