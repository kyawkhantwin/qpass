package domain

type TicketStatus string

const (
	StatusWaiting   TicketStatus = "WAITING"
	StatusCalled    TicketStatus = "CALLED"
	StatusServing   TicketStatus = "SERVING"
	StatusCompleted TicketStatus = "COMPLETED"
	StatusSkipped   TicketStatus = "SKIPPED"
	StatusCancelled TicketStatus = "CANCELLED"
)

func ValidStatus(s TicketStatus) bool {
	switch s {
	case StatusWaiting, StatusCalled, StatusServing, StatusCompleted, StatusSkipped, StatusCancelled:
		return true
	default:
		return false
	}
}

type EventType string

const (
	EventCreated     EventType = "CREATED"
	EventCalled      EventType = "CALLED"
	EventRecalled    EventType = "RECALLED"
	EventStarted     EventType = "STARTED"
	EventCompleted   EventType = "COMPLETED"
	EventSkipped     EventType = "SKIPPED"
	EventRequeued    EventType = "REQUEUED"
	EventTransferred EventType = "TRANSFERRED"
	EventCancelled   EventType = "CANCELLED"
)
