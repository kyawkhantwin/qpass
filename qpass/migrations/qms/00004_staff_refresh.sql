-- +goose Up
CREATE TABLE staff_refresh_tokens (
    token_hash bytea PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_version integer NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX staff_refresh_expiry ON staff_refresh_tokens (expires_at);

-- +goose Down
DROP TABLE staff_refresh_tokens;
