package application

import (
	"context"
	"encoding/json"
	"time"

	"qpass/internal/modules/queue/domain"
)

type BranchInfo struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Active   bool   `json:"is_active"`
}

type CounterState struct {
	ID       string
	BranchID string
	UserID   *string
	Code     string
	Name     string
	Status   string
	Active   bool
}

type ServiceState struct {
	ID       string
	BranchID string
	Name     string
	NameMM   string
	Prefix   string
	Active   bool
}

type ServiceWaitingCount struct {
	ServiceID     string `json:"service_id"`
	ServiceName   string `json:"service_name"`
	ServiceNameMM string `json:"service_name_mm,omitempty"`
	Prefix        string `json:"prefix"`
	WaitingCount  int    `json:"waiting_count"`
}

type DisplayWaitingTicket struct {
	ID       string    `json:"id"`
	Priority int       `json:"priority"`
	QueuedAt time.Time `json:"queued_at"`
	Number   string    `json:"ticket_number"`
	Service  string    `json:"service_name"`
}

type DisplayView uint8

const (
	DisplayAll DisplayView = iota
	DisplayActive
	DisplayWaiting
)

type DisplayState struct {
	BranchRevision int64                  `json:"branch_revision"`
	WaitingTickets []DisplayWaitingTicket `json:"waiting_tickets"`
	Branch         BranchInfo             `json:"branch"`
	BusinessDate   string                 `json:"business_date"`
	ActiveCalls    []domain.Ticket        `json:"active_calls"`
	RecentCalls    []domain.Ticket        `json:"recent_calls"`
	WaitingCounts  []ServiceWaitingCount  `json:"waiting_counts"`
	TotalWaiting   int                    `json:"total_waiting"`
	GeneratedAt    time.Time              `json:"generated_at"`
}

type ListFilter struct {
	BranchID     string
	ServiceID    string
	Status       string
	BusinessDate string
	Limit        int
	Offset       int
}

type InsertTicketParams struct {
	BranchID       string
	ServiceID      string
	RequestID      string
	CreatorType    string
	CreatorSubject string
	TicketNumber   string
	SequenceNumber int
	BusinessDate   string
	Priority       int
}

type InsertEventParams struct {
	BranchID  string
	TicketID  string
	CounterID *string
	UserID    *string
	DeviceID  *string
	RequestID string
	EventType domain.EventType
	Metadata  json.RawMessage
}

type TransitionTicketParams struct {
	BranchID       string
	TicketID       string
	NextStatus     domain.TicketStatus
	Action         domain.Action
	CounterID      *string
	ServedBy       *string
	TargetService  *string
	ClearCounter   bool
	ResetQueueTime bool
}

type Repository interface {
	WithinTransaction(ctx context.Context, fn func(TxRepository) error) error
	GetTicket(ctx context.Context, branchID, ticketID string) (domain.Ticket, error)
	ListTickets(ctx context.Context, filter ListFilter) ([]domain.Ticket, int, error)
	ListTicketEvents(ctx context.Context, branchID, ticketID string, limit, offset int) ([]domain.Event, int, error)
	CounterQueue(ctx context.Context, branchID, userID, businessDate string, status domain.TicketStatus, ticketNumber string, limit, offset int) ([]domain.Ticket, int, error)
	CounterCurrentTicket(ctx context.Context, branchID, userID string) (*domain.Ticket, error)
	BranchInfo(ctx context.Context, branchID string) (BranchInfo, error)
	DisplayState(ctx context.Context, branch BranchInfo, businessDate string, waitingLimit int, view DisplayView) (DisplayState, error)
}

type TxRepository interface {
	Reserve(context.Context, Command) ([]byte, error)
	Remember(context.Context, Command, []byte) error
	TransferTarget(context.Context, string, string) (ServiceState, error)
	ResetServiceSequence(ctx context.Context, branchID, serviceID, businessDate string) (int, error)
	FindByRequestID(ctx context.Context, requestID string) (domain.Ticket, bool, error)
	LockBranch(ctx context.Context, branchID string) (BranchInfo, error)
	LockService(ctx context.Context, branchID, serviceID string) (ServiceState, error)
	NextServiceSequence(ctx context.Context, branchID, serviceID, businessDate string) (prefix string, seq int, err error)
	InsertTicket(ctx context.Context, params InsertTicketParams) (domain.Ticket, error)
	Enqueue(context.Context, QueueNotification) error
	InsertEvent(ctx context.Context, params InsertEventParams) (domain.Event, error)
	LockCounterByOperator(ctx context.Context, branchID, userID string) (CounterState, error)
	HasCounterActiveTicket(ctx context.Context, branchID, counterID string) (bool, error)
	SelectNextWaitingTicket(ctx context.Context, branchID, businessDate, counterID string) (domain.Ticket, bool, error)
	LockTicket(ctx context.Context, branchID, ticketID string) (domain.Ticket, error)
	TransitionTicket(ctx context.Context, params TransitionTicketParams) (domain.Ticket, error)
	ServiceSummary(ctx context.Context, branchID, serviceID string) (ServiceState, error)
}
