package queuehttp

type GenerateTicketRequest struct {
	BranchID  string `json:"branch_id" validate:"omitempty,uuid"`
	ServiceID string `json:"service_id" validate:"required,uuid"`
	RequestID string `json:"request_id" validate:"required,uuid"`
	Priority  int    `json:"priority" validate:"gte=0,lte=100"`
}

type ActionRequest struct {
	RequestID string `json:"request_id" validate:"omitempty,uuid"`
}

type TransferRequest struct {
	TargetServiceID string `json:"target_service_id" validate:"required,uuid"`
	Reason          string `json:"reason" validate:"omitempty,max=250"`
	RequestID       string `json:"request_id" validate:"omitempty,uuid"`
}

type CancelRequest struct {
	BranchID  string `json:"branch_id" validate:"omitempty,uuid"`
	Reason    string `json:"reason" validate:"omitempty,max=250"`
	RequestID string `json:"request_id" validate:"omitempty,uuid"`
}
