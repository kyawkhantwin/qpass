package outbox

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"qpass/internal/modules/queue/application"
)

type Route struct {
	Mode  string `json:"mode"`
	Epoch string `json:"epoch"`
}
type Event struct {
	Schema int   `json:"schema_version"`
	Route  Route `json:"route"`
	application.QueueNotification
	CounterStatus string `json:"counter_status,omitempty"`
}

func (e Event) Subject() string { return "qpass.branch." + e.BranchID + "." + e.Type }
func (r Route) Insert(ctx context.Context, tx pgx.Tx, n application.QueueNotification) error {
	if r.Mode == "" || r.Mode == "local" {
		return nil
	}
	return save(ctx, tx, Event{Schema: 1, Route: r, QueueNotification: n})
}
func save(ctx context.Context, tx pgx.Tx, e Event) error {
	e.OccurredAt = e.OccurredAt.UTC()
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO realtime_outbox(event_id,branch_id,revision,subject,payload)
 VALUES($1,$2,NULLIF($3::bigint,0),$4,$5)`, e.EventID, e.BranchID, e.BranchRevision, e.Subject(), b)
	return err
}

func (r Route) Counter(ctx context.Context, tx pgx.Tx, branch, id, code, previous, status string, operator *string) error {
	if r.Mode == "" || r.Mode == "local" {
		return nil
	}
	var e Event
	e.Schema = 1
	e.Route = r
	e.BranchID = branch
	e.CounterStatus = status
	e.Type = map[string]string{"OPEN": "counter.opened", "PAUSED": "counter.paused", "CLOSED": "counter.closed"}[status]
	if previous == "PAUSED" && status == "OPEN" {
		e.Type = "counter.resumed"
	}
	e.Data.CounterID = id
	e.Data.CounterCode = code
	err := tx.QueryRow(ctx, `INSERT INTO counter_status_events(branch_id,counter_id,operator_id,previous_status,status)
 VALUES($1,$2,$3,$4,$5) RETURNING id::text,occurred_at`, branch, id, operator, previous, status).Scan(&e.EventID, &e.OccurredAt)
	if err != nil {
		return err
	}
	e.RequestID = e.EventID
	return save(ctx, tx, e)
}
