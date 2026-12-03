BEGIN;

CREATE TYPE ticket_status AS ENUM (
    'WAITING', 'CALLED', 'SERVING', 'COMPLETED', 'SKIPPED', 'CANCELLED'
);

CREATE TYPE queue_event_type AS ENUM (
    'CREATED', 'CALLED', 'RECALLED', 'STARTED', 'COMPLETED',
    'SKIPPED', 'REQUEUED', 'TRANSFERRED', 'CANCELLED'
);

CREATE TABLE queue_tickets (
    id uuid PRIMARY KEY,
    branch_id uuid NOT NULL REFERENCES branches(id),
    service_id uuid NOT NULL REFERENCES services(id),
    counter_id uuid REFERENCES counters(id),
    served_by uuid REFERENCES users(id),
    request_id uuid NOT NULL UNIQUE,
    ticket_number varchar(20) NOT NULL,
    business_date date NOT NULL,
    status ticket_status NOT NULL DEFAULT 'WAITING',
    priority integer NOT NULL DEFAULT 0,
    queued_at timestamptz,
    called_at timestamptz,
    started_at timestamptz,
    completed_at timestamptz,
    created_at timestamptz,
    updated_at timestamptz,
    UNIQUE (branch_id, business_date, ticket_number)
);

CREATE INDEX queue_tickets_lookup_idx
    ON queue_tickets (branch_id, service_id, business_date, status);

CREATE TABLE queue_events (
    id uuid PRIMARY KEY,
    ticket_id uuid NOT NULL REFERENCES queue_tickets(id),
    counter_id uuid REFERENCES counters(id),
    user_id uuid REFERENCES users(id),
    event_type queue_event_type NOT NULL,
    metadata jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX queue_events_ticket_created_idx ON queue_events (ticket_id, created_at);

COMMIT;
