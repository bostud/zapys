package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// IsUUID reports whether s is a textual UUID, so adapters can treat other ids
// as "not found" without a round trip.
func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !isHex(c):
			return false
		}
	}
	return true
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// UUIDs keeps the ids of ids that are UUIDs.
func UUIDs[T ~string](ids []T) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if IsUUID(string(id)) {
			out = append(out, string(id))
		}
	}
	return out
}

// Code is the SQLSTATE of a Postgres error, or "".
func Code(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// SQLSTATE codes adapters map to domain errors.
const (
	UniqueViolation = "23505"
	InvalidText     = "22P02" // e.g. an id that is not a uuid
)
