package domain

type Action string

const (
	ActionCall     Action = "CALL"
	ActionRecall   Action = "RECALL"
	ActionStart    Action = "START"
	ActionComplete Action = "COMPLETE"
	ActionSkip     Action = "SKIP"
	ActionCancel   Action = "CANCEL"
	ActionRequeue  Action = "REQUEUE"
	ActionTransfer Action = "TRANSFER"
)

var transitions = map[TicketStatus]map[Action]TicketStatus{
	StatusWaiting: {
		ActionCall:     StatusCalled,
		ActionCancel:   StatusCancelled,
		ActionTransfer: StatusWaiting,
	},
	StatusCalled: {
		ActionRecall:   StatusCalled,
		ActionStart:    StatusServing,
		ActionSkip:     StatusSkipped,
		ActionCancel:   StatusCancelled,
		ActionTransfer: StatusWaiting,
	},
	StatusServing: {
		ActionComplete: StatusCompleted,
		ActionCancel:   StatusCancelled,
		ActionTransfer: StatusWaiting,
	},
	StatusSkipped: {
		ActionRequeue: StatusWaiting,
		ActionCancel:  StatusCancelled,
	},
}

// NextStatus validates and computes the next ticket status for an action.
func NextStatus(current TicketStatus, action Action) (TicketStatus, bool) {
	next, ok := transitions[current][action]
	return next, ok
}
