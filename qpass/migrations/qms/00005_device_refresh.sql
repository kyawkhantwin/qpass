-- +goose Up
CREATE TABLE device_refresh_tokens (
    token_hash bytea PRIMARY KEY,
    device_id text NOT NULL,
    branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    device_revision text NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX device_refresh_expiry ON device_refresh_tokens (expires_at);
CREATE INDEX device_refresh_device ON device_refresh_tokens (device_id);

-- +goose Down
DROP TABLE device_refresh_tokens;
