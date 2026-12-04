-- +goose Up
CREATE TABLE paired_displays (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id uuid NOT NULL REFERENCES branches(id),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    code_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    paired_at timestamptz
);

-- +goose Down
DROP TABLE paired_displays;
