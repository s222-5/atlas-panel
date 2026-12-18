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

	"github.com/atlas-panel/atlas/internal/models"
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

func scanUndoRequest(sc rowScanner) (models.UndoRequest, error) {
	var r models.UndoRequest
	var decidedAt, createdAt, expiresAt string
	if err := sc.Scan(&r.ID, &r.AuditLogID, &r.RequesterID, &r.RequesterName, &r.Reason, &r.Status, &r.Strategy, &r.DecidedBy, &decidedAt, &r.DecisionNote, &createdAt, &expiresAt); err != nil {
		return r, err
	}
	r.DecidedAt = parseTime(decidedAt)
	r.CreatedAt = parseTime(createdAt)
	r.DecidedExpiresAt = parseTime(expiresAt)
	return r, nil
}

// GetUndoRequestByID returns a single undo request by ID.
func (s *Store) GetUndoRequestByID(id string) (*models.UndoRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow(`SELECT id, audit_log_id, requester_id, requester_name, reason, status, strategy, decided_by, decided_at, decision_note, created_at, decided_expires_at FROM undo_requests WHERE id = ?`, id)
	r, err := scanUndoRequest(row)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// GetUndoRequestByAuditLog returns the undo request linked to an audit log ID.
func (s *Store) GetUndoRequestByAuditLog(auditLogID string) (*models.UndoRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow(`SELECT id, audit_log_id, requester_id, requester_name, reason, status, strategy, decided_by, decided_at, decision_note, created_at, decided_expires_at FROM undo_requests WHERE audit_log_id = ? ORDER BY created_at DESC, rowid DESC LIMIT 1`, auditLogID)
	r, err := scanUndoRequest(row)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// GetUndoRequestsByRequester returns all undo requests by a specific requester.
func (s *Store) GetUndoRequestsByRequester(requesterID string) ([]models.UndoRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT id, audit_log_id, requester_id, requester_name, reason, status, strategy, decided_by, decided_at, decision_note, created_at, decided_expires_at FROM undo_requests WHERE requester_id = ? ORDER BY created_at DESC`, requesterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var requests []models.UndoRequest
	for rows.Next() {
		r, err := scanUndoRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, r)
	}
	return requests, nil
}

// GetAllUndoRequests returns all undo requests in the system.
func (s *Store) GetAllUndoRequests() ([]models.UndoRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT id, audit_log_id, requester_id, requester_name, reason, status, strategy, decided_by, decided_at, decision_note, created_at, decided_expires_at FROM undo_requests ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var requests []models.UndoRequest
	for rows.Next() {
		r, err := scanUndoRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, r)
	}
	return requests, nil
}

// UpdateUndoRequest updates an existing undo request.
func (s *Store) UpdateUndoRequest(request models.UndoRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`UPDATE undo_requests SET status = ?, decided_by = ?, decided_at = ?, decision_note = ?, strategy = ? WHERE id = ?`,
		request.Status, request.DecidedBy, fmtTime(request.DecidedAt), request.DecisionNote, request.Strategy, request.ID)
	return err
}

// CreateUndoRequest creates a new undo request.
func (s *Store) CreateUndoRequest(request models.UndoRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(
		`INSERT INTO undo_requests (id, audit_log_id, requester_id, requester_name, reason, status, strategy, decided_by, decided_at, decision_note, created_at, decided_expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		request.ID, request.AuditLogID, request.RequesterID, request.RequesterName,
		request.Reason, request.Status, request.Strategy, request.DecidedBy,
		fmtTime(request.DecidedAt), request.DecisionNote, fmtTime(request.CreatedAt),
		fmtTime(request.DecidedExpiresAt),
	)
	return err
}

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
