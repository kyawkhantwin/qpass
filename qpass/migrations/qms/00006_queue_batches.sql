-- +goose Up
ALTER TABLE services
    ADD COLUMN sequence_batch integer NOT NULL DEFAULT 1 CHECK (sequence_batch > 0),
    DROP CONSTRAINT services_check,
    ADD CHECK (last_sequence_date IS NOT NULL OR last_number = 0);

ALTER TABLE queue_tickets
    ADD COLUMN sequence_batch integer NOT NULL DEFAULT 1 CHECK (sequence_batch > 0);

-- +goose StatementBegin
DO $$
DECLARE
    constraint_name text;
BEGIN
    FOR constraint_name IN
        SELECT conname FROM pg_constraint
        WHERE conrelid = 'queue_tickets'::regclass AND contype = 'u'
          AND pg_get_constraintdef(oid) IN (
              'UNIQUE (branch_id, business_date, ticket_number)',
              'UNIQUE (branch_id, original_service_id, business_date, sequence_number)'
          )
    LOOP
        EXECUTE format('ALTER TABLE queue_tickets DROP CONSTRAINT %I', constraint_name);
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE queue_tickets
    ADD CONSTRAINT queue_tickets_batch_number_key UNIQUE (branch_id, business_date, sequence_batch, ticket_number),
    ADD CONSTRAINT queue_tickets_batch_sequence_key UNIQUE (branch_id, original_service_id, business_date, sequence_batch, sequence_number);

-- +goose Down
ALTER TABLE queue_tickets
    DROP CONSTRAINT queue_tickets_batch_number_key,
    DROP CONSTRAINT queue_tickets_batch_sequence_key,
    DROP COLUMN sequence_batch,
    ADD UNIQUE (branch_id, business_date, ticket_number),
    ADD UNIQUE (branch_id, original_service_id, business_date, sequence_number);

UPDATE services SET last_sequence_date = NULL WHERE last_number = 0;
ALTER TABLE services
    DROP COLUMN sequence_batch,
    ADD CONSTRAINT services_check CHECK ((last_sequence_date IS NULL) = (last_number = 0));
