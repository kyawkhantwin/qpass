package realtime

import (
	"context"
	"encoding/json"

	"qpass/internal/modules/queue/application"
)

// Publisher adapts queue application notifications into branch-isolated WebSocket broadcasts.
type Publisher struct {
	Hub *Hub
}

func (p Publisher) Publish(_ context.Context, event application.QueueNotification) error {
	if p.Hub == nil {
		return nil
	}
	data, err := json.Marshal(event.Data)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(Message{
		BranchRevision: event.BranchRevision,
		Version:        1,
		EventID:        event.EventID,
		Type:           event.Type,
		BranchID:       event.BranchID,
		OccurredAt:     event.OccurredAt,
		Data:           data,
	})
	if err != nil {
		return err
	}
	p.Hub.Broadcast(OperationsRoom(event.BranchID), raw)
	if event.DisplayPublic {
		p.Hub.Broadcast(DisplayRoom(event.BranchID), raw)
	}
	return nil
}
