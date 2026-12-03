package migrations

import "embed"

// QMS holds the embedded seven-table Goose SQL migrations.
//
//go:embed qms/*.sql
var QMS embed.FS
