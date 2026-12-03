-- +goose Up
CREATE TYPE ticket_status AS ENUM ('WAITING', 'CALLED', 'SERVING', 'COMPLETED', 'SKIPPED', 'CANCELLED');
CREATE TYPE queue_event_type AS ENUM (
    'CREATED', 'CALLED', 'RECALLED', 'STARTED', 'COMPLETED', 'SKIPPED', 'REQUEUED', 'TRANSFERRED', 'CANCELLED'
);

CREATE TABLE queue_tickets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id uuid NOT NULL REFERENCES branches(id),
    original_service_id uuid NOT NULL,
    service_id uuid NOT NULL,
    counter_id uuid,
    served_by uuid REFERENCES users(id),
    request_id uuid NOT NULL UNIQUE,
    creator_type text NOT NULL CHECK (creator_type IN ('USER', 'DEVICE')),
    creator_subject text NOT NULL CHECK (btrim(creator_subject) <> ''),
    ticket_number varchar(20) NOT NULL,
    sequence_number integer NOT NULL CHECK (sequence_number > 0),
    business_date date NOT NULL,
    status ticket_status NOT NULL DEFAULT 'WAITING',
    priority integer NOT NULL DEFAULT 0,
    queued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    called_at timestamptz,
    started_at timestamptz,
    completed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (branch_id, id),
    UNIQUE (branch_id, business_date, ticket_number),
    UNIQUE (branch_id, original_service_id, business_date, sequence_number),
    FOREIGN KEY (branch_id, original_service_id) REFERENCES services (branch_id, id),
    FOREIGN KEY (branch_id, service_id) REFERENCES services (branch_id, id),
    FOREIGN KEY (branch_id, counter_id) REFERENCES counters (branch_id, id),
    CHECK (status NOT IN ('CALLED', 'SERVING') OR (counter_id IS NOT NULL AND served_by IS NOT NULL AND called_at IS NOT NULL))
);

CREATE UNIQUE INDEX uq_counter_active_ticket ON queue_tickets (counter_id)
    WHERE status IN ('CALLED', 'SERVING');
CREATE INDEX idx_queue_waiting ON queue_tickets (branch_id, business_date, service_id, priority DESC, queued_at, id)
    WHERE status = 'WAITING';

CREATE TABLE queue_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    counter_id uuid,
    user_id uuid REFERENCES users(id),
    device_id text,
    request_id uuid NOT NULL,
    event_type queue_event_type NOT NULL,
    metadata jsonb CHECK (metadata IS NULL OR jsonb_typeof(metadata) = 'object'),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (branch_id, ticket_id) REFERENCES queue_tickets (branch_id, id),
    FOREIGN KEY (branch_id, counter_id) REFERENCES counters (branch_id, id),
    CHECK (user_id IS NULL OR device_id IS NULL)
);

CREATE INDEX idx_queue_events_ticket ON queue_events (ticket_id, created_at, id);

-- Verify new assignments without preventing a user from moving branches after
-- their historical tickets and events have been recorded.
-- +goose StatementBegin
CREATE FUNCTION enforce_queue_actor_branch()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actor_id uuid;
BEGIN
    IF TG_TABLE_NAME = 'queue_tickets' THEN
        actor_id := NEW.served_by;
    ELSE
        actor_id := NEW.user_id;
    END IF;
    IF actor_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM users
        WHERE id = actor_id AND (
            (branch_id = NEW.branch_id AND (TG_TABLE_NAME <> 'queue_tickets' OR role = 'OPERATOR'))
            OR (TG_TABLE_NAME = 'queue_events' AND role = 'SUPER_ADMIN')
        )
        FOR SHARE
    ) THEN
        RAISE EXCEPTION 'queue actor is outside the allowed branch or role'
            USING ERRCODE = '23503', CONSTRAINT = 'queue_actor_branch';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER ticket_actor_branch BEFORE INSERT OR UPDATE OF branch_id, served_by ON queue_tickets
    FOR EACH ROW EXECUTE FUNCTION enforce_queue_actor_branch();
CREATE TRIGGER event_actor_branch BEFORE INSERT ON queue_events
    FOR EACH ROW EXECUTE FUNCTION enforce_queue_actor_branch();

-- +goose StatementBegin
CREATE FUNCTION reject_queue_event_changes()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'queue events are append-only' USING ERRCODE = '55000';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER queue_events_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON queue_events
    FOR EACH STATEMENT EXECUTE FUNCTION reject_queue_event_changes();

-- +goose Down
DROP TABLE queue_events;
DROP FUNCTION reject_queue_event_changes();
DROP TABLE queue_tickets;
DROP FUNCTION enforce_queue_actor_branch();
DROP TYPE queue_event_type;
DROP TYPE ticket_status;
