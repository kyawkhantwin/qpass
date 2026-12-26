-- +goose Up
CREATE TABLE queue_commands (
    branch_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    request_id uuid NOT NULL,
    fingerprint bytea NOT NULL,
    result jsonb,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (branch_id, actor_id, request_id)
);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT FROM queue_commands) THEN
 RAISE EXCEPTION 'Preserve queue command receipts during rollback';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE queue_commands;
