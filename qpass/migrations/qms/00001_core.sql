-- +goose Up
CREATE TABLE branches (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code varchar(20) NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9][A-Z0-9_-]{1,19}$'),
    name varchar(100) NOT NULL CHECK (btrim(name) <> ''),
    timezone text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id uuid REFERENCES branches(id),
    username varchar(64) NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9][a-z0-9_.-]{2,63}$'),
    display_name varchar(100) NOT NULL CHECK (btrim(display_name) <> ''),
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('SUPER_ADMIN', 'ADMIN', 'OPERATOR')),
    is_active boolean NOT NULL DEFAULT true,
    token_version integer NOT NULL DEFAULT 1 CHECK (token_version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (branch_id, id),
    CHECK ((role = 'SUPER_ADMIN') = (branch_id IS NULL))
);

CREATE TABLE services (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id uuid NOT NULL REFERENCES branches(id),
    name varchar(100) NOT NULL CHECK (btrim(name) <> ''),
    name_mm varchar(100),
    prefix varchar(5) NOT NULL CHECK (prefix ~ '^[A-Z]{1,5}$'),
    display_order integer NOT NULL DEFAULT 0 CHECK (display_order BETWEEN 0 AND 10000),
    is_active boolean NOT NULL DEFAULT true,
    last_number integer NOT NULL DEFAULT 0 CHECK (last_number >= 0),
    last_sequence_date date,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (branch_id, id),
    UNIQUE (branch_id, prefix),
    CHECK ((last_sequence_date IS NULL) = (last_number = 0))
);

CREATE TABLE counters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id uuid NOT NULL REFERENCES branches(id),
    user_id uuid,
    code varchar(20) NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9_-]{0,19}$'),
    name varchar(100) NOT NULL CHECK (btrim(name) <> ''),
    status text NOT NULL DEFAULT 'CLOSED' CHECK (status IN ('CLOSED', 'OPEN', 'PAUSED')),
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (branch_id, id),
    UNIQUE (branch_id, code),
    FOREIGN KEY (branch_id, user_id) REFERENCES users (branch_id, id),
    CHECK (status = 'CLOSED' OR (is_active AND user_id IS NOT NULL))
);

CREATE UNIQUE INDEX uq_counter_operator ON counters (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE counter_services (
    branch_id uuid NOT NULL,
    counter_id uuid NOT NULL,
    service_id uuid NOT NULL,
    PRIMARY KEY (branch_id, counter_id, service_id),
    FOREIGN KEY (branch_id, counter_id) REFERENCES counters (branch_id, id),
    FOREIGN KEY (branch_id, service_id) REFERENCES services (branch_id, id)
);

CREATE INDEX idx_counter_services_service ON counter_services (service_id);

-- +goose Down
DROP TABLE counter_services;
DROP TABLE counters;
DROP TABLE services;
DROP TABLE users;
DROP TABLE branches;
