-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY idx_queue_recent_calls
ON queue_tickets (branch_id, business_date, called_at DESC, id)
WHERE called_at IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY idx_queue_recent_calls;
