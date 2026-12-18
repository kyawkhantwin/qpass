-- +goose Up
CREATE TABLE queue_branch_revisions (
    branch_id uuid PRIMARY KEY REFERENCES branches(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0)
);

ALTER TABLE queue_events ADD COLUMN branch_revision bigint;
CREATE UNIQUE INDEX uq_queue_events_branch_revision ON queue_events (branch_id, branch_revision)
    WHERE branch_revision IS NOT NULL;

-- +goose Down
DROP INDEX uq_queue_events_branch_revision;
ALTER TABLE queue_events DROP COLUMN branch_revision;
DROP TABLE queue_branch_revisions;
