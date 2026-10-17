// Package db provides the SQLite-backed data store for Atlas Panel
// (modernc.org/sqlite, CGO-free). The exported Store API is unchanged from
// the previous JSON implementation; the schema lives in docs/sqlite-schema.sql
// and is bootstrapped from schema.go. Legacy data/db/*.json collections are
// migrated exactly once by migrate.go (step D).
package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Common errors.
var (
	ErrNotFound      = errors.New("db: record not found")
	ErrAlreadyExists = errors.New("db: record already exists")
)

// zeroTimeText is how fmtTime renders the zero time; expiry queries exclude
// it to mirror the JSON store's "zero means no expiry" behaviour.
const zeroTimeText = "0001-01-01T00:00:00.000000000Z"

// ---------------------------------------------------------------------------
// Store — the central data access object
// ---------------------------------------------------------------------------

// Store is the SQLite-backed data access object. It is safe for concurrent
// use; mu keeps multi-statement writes atomic (matching the old store's
// semantics) and the single connection serialises the rest.
type Store struct {
	dir string // data/db — legacy JSON location, used by the migration
	db  *sql.DB
	mu  sync.RWMutex
}

// Init opens (creating if needed) the SQLite database at
// <dataDir>/atlas.db, bootstraps the schema and runs the one-time JSON
// migration when legacy collections are present.
func Init(dataDir string) (*Store, error) {
	dbDir := filepath.Join(dataDir, "db")
	if err := os.MkdirAll(dbDir, 0700); err != nil {
		return nil, fmt.Errorf("db: create dir: %w", err)
	}

	sq, err := sql.Open("sqlite", filepath.Join(dataDir, "atlas.db"))
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}
	// One connection: behaviour matches the old single-mutex store and the
	// data-dir flock already excludes any second process.
	sq.SetMaxOpenConns(1)

	for _, pragma := range []string{
		`PRAGMA journal_mode = WAL`,
		`PRAGMA foreign_keys = ON`,
		`PRAGMA busy_timeout = 5000`,
	} {
		if _, err := sq.Exec(pragma); err != nil {
			sq.Close()
			return nil, fmt.Errorf("db: pragma: %w", err)
		}
	}

	if _, err := sq.Exec(schemaDDL); err != nil {
		sq.Close()
		return nil, fmt.Errorf("db: schema: %w", err)
	}

	s := &Store{dir: dbDir, db: sq}
	if err := s.migrateIfNeeded(dataDir); err != nil {
		sq.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the database handle (checkpoints the WAL).
func (s *Store) Close() error {
	return s.db.Close()
}

// ---------------------------------------------------------------------------
// Encoding helpers
// ---------------------------------------------------------------------------

// fmtTime renders times as fixed-width RFC3339 in UTC (always 9 fraction
// digits, literal Z) so lexicographic TEXT comparison is chronological —
// required by the expires_at/timestamp range queries. Instants survive
// round-trips exactly; the audit chain hashes only Unix seconds anyway.
func fmtTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

// parseTime parses fmtTime output; unparsable values yield the zero time
// (fail-closed for expiry comparisons).
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// jsonMap encodes a string map for a JSON TEXT column.
func jsonMap(m map[string]string) string {
	if len(m) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// decodeMap inverts jsonMap; empty results become nil to mirror the JSON
// store's omitempty round-trip.
func decodeMap(s string) map[string]string {
	var m map[string]string
	if s == "" || json.Unmarshal([]byte(s), &m) != nil || len(m) == 0 {
		return nil
	}
	return m
}

// jsonSlice encodes a string slice for a JSON TEXT column.
func jsonSlice(v []string) string {
	if len(v) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// decodeSlice inverts jsonSlice; empty results become nil (omitempty parity).
func decodeSlice(s string) []string {
	var v []string
	if s == "" || json.Unmarshal([]byte(s), &v) != nil || len(v) == 0 {
		return nil
	}
	return v
}

// btoi converts a bool to the 0/1 integer used by the schema.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// affected converts an UPDATE/DELETE result to a "rows matched" answer.
func affected(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// execer is satisfied by both *sql.DB and *sql.Tx so the row-insert helpers
// can be reused by the JSON migration.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// rowScanner is satisfied by *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}
