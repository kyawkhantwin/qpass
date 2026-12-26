package application

import (
	"context"
	"time"

	"qpass/internal/modules/queue/domain"
)

type QueueNotification struct {
	BranchRevision int64            `json:"branch_revision"`
	RequestID      string           `json:"request_id"`
	EventID        string           `json:"event_id"`
	Type           string           `json:"event_type"`
	BranchID       string           `json:"branch_id"`
	OccurredAt     time.Time        `json:"occurred_at"`
	DisplayPublic  bool             `json:"display_public"`
	Data           NotificationData `json:"data"`
}

type NotificationData struct {
	BusinessDate   string              `json:"business_date,omitempty"`
	PreviousStatus domain.TicketStatus `json:"previous_status,omitempty"`
	QueuedAt       *time.Time          `json:"queued_at,omitempty"`
	Priority       int                 `json:"priority"`
	TicketID       string              `json:"ticket_id"`
	TicketNumber   string              `json:"ticket_number"`
	Status         domain.TicketStatus `json:"status"`
	ServiceID      string              `json:"service_id"`
	ServiceName    string              `json:"service_name,omitempty"`
	ServiceNameMM  string              `json:"service_name_mm,omitempty"`
	CounterID      string              `json:"counter_id,omitempty"`
	CounterCode    string              `json:"counter_code,omitempty"`
	CounterName    string              `json:"counter_name,omitempty"`
	FromServiceID  string              `json:"from_service_id,omitempty"`
	ToServiceID    string              `json:"to_service_id,omitempty"`
}

// EventPublisher delivers post-commit queue notifications without failing committed transactions.
type EventPublisher interface {
	Publish(ctx context.Context, event QueueNotification) error
}

type NoopPublisher struct{}

func (NoopPublisher) Publish(context.Context, QueueNotification) error { return nil }
