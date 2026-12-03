package database

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// PgConstraint returns the SQLSTATE code and constraint name if err is a *pgconn.PgError.
func PgConstraint(err error) (code, constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return "", "", false
	}
	return pgErr.Code, pgErr.ConstraintName, true
}

// IsUniqueViolation reports whether err is PostgreSQL unique_violation (23505),
// optionally matching a specific constraint name when non-empty.
func IsUniqueViolation(err error, constraint string) bool {
	code, name, ok := PgConstraint(err)
	return ok && code == "23505" && (constraint == "" || name == constraint)
}

// IsForeignKeyViolation reports whether err is PostgreSQL foreign_key_violation (23503),
// optionally matching a specific constraint name when non-empty.
func IsForeignKeyViolation(err error, constraint string) bool {
	code, name, ok := PgConstraint(err)
	return ok && code == "23503" && (constraint == "" || name == constraint)
}

// IsCheckViolation reports whether err is PostgreSQL check_violation (23514),
// optionally matching a specific constraint name when non-empty.
func IsCheckViolation(err error, constraint string) bool {
	code, name, ok := PgConstraint(err)
	return ok && code == "23514" && (constraint == "" || name == constraint)
}

// IsSerializationFailure reports whether err is serialization_failure (40001) or deadlock_detected (40P01).
func IsSerializationFailure(err error) bool {
	code, _, ok := PgConstraint(err)
	return ok && (code == "40001" || code == "40P01")
}
