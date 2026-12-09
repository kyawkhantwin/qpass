package domain

import (
	"fmt"
	"time"
)

type Ticket struct {
	ID                string       `json:"id"`
	BranchID          string       `json:"branch_id"`
	OriginalServiceID string       `json:"original_service_id"`
	ServiceID         string       `json:"service_id"`
	ServiceName       string       `json:"service_name,omitempty"`
	ServiceNameMM     string       `json:"service_name_mm,omitempty"`
	ServicePrefix     string       `json:"service_prefix,omitempty"`
	CounterID         *string      `json:"counter_id,omitempty"`
	CounterCode       string       `json:"counter_code,omitempty"`
	CounterName       string       `json:"counter_name,omitempty"`
	ServedBy          *string      `json:"served_by,omitempty"`
	RequestID         string       `json:"request_id"`
	CreatorType       string       `json:"creator_type"`
	CreatorSubject    string       `json:"creator_subject"`
	TicketNumber      string       `json:"ticket_number"`
	SequenceNumber    int          `json:"sequence_number"`
	SequenceBatch     int          `json:"sequence_batch"`
	BusinessDate      string       `json:"business_date"`
	BranchTimezone    string       `json:"branch_timezone,omitempty"`
	Status            TicketStatus `json:"status"`
	Priority          int          `json:"priority"`
	QueuedAt          time.Time    `json:"queued_at"`
	CalledAt          *time.Time   `json:"called_at,omitempty"`
	StartedAt         *time.Time   `json:"started_at,omitempty"`
	CompletedAt       *time.Time   `json:"completed_at,omitempty"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

func FormatTicketNumber(prefix string, seq int) string {
	return fmt.Sprintf("%s-%04d", prefix, seq)
}

func BusinessDate(now time.Time, timezone string) (string, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return "", err
	}
	return now.In(loc).Format(time.DateOnly), nil
}
