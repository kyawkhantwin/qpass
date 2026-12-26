-- +goose Up
CREATE TABLE counter_status_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 branch_id uuid NOT NULL, counter_id uuid NOT NULL, operator_id uuid,
 previous_status text NOT NULL, status text NOT NULL,
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE realtime_outbox (
 event_id uuid PRIMARY KEY, branch_id uuid NOT NULL, revision bigint,
 subject text NOT NULL, payload jsonb NOT NULL,
 status text NOT NULL DEFAULT 'PENDING' CHECK(status IN ('PENDING','PROCESSING','PUBLISHED','FAILED')),
 attempts integer NOT NULL DEFAULT 0,
 available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease uuid, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 published_at timestamptz, last_error text,
 UNIQUE(branch_id,revision)
);
CREATE INDEX outbox_unpublished ON realtime_outbox(created_at,status) WHERE status<>'PUBLISHED';
CREATE INDEX outbox_ready ON realtime_outbox(available_at) WHERE status IN ('PENDING','PROCESSING');
CREATE INDEX outbox_order ON realtime_outbox(branch_id,revision) WHERE status IN ('PENDING','PROCESSING');
CREATE INDEX outbox_cleanup ON realtime_outbox(published_at) WHERE status='PUBLISHED';
CREATE TABLE websocket_tickets (
 digest bytea PRIMARY KEY, binding jsonb NOT NULL, expires_at timestamptz NOT NULL
);
CREATE INDEX websocket_expiry ON websocket_tickets(expires_at);
-- +goose Down
-- Application rollback leaves data intact. Refuse accidental loss of history.
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT FROM realtime_outbox) OR EXISTS(SELECT FROM counter_status_events) OR EXISTS(SELECT FROM websocket_tickets) THEN
 RAISE EXCEPTION 'Keep migration 8 applied while realtime records exist';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE websocket_tickets, realtime_outbox, counter_status_events;
