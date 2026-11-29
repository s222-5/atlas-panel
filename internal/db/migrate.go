package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// schemaVersion is the single supported schema revision; the step-D
// migration stamps it after a successful import.
const schemaVersion = 1

// jsonCollections are the legacy JSON files read by the step-D migration.
var jsonCollections = []string{
	"users.json",
	"sessions.json",
	"root_sessions.json",
	"undo_entries.json",
	"audit_log.json",
	"snippets.json",
	"undo_requests.json",
}

// migrateIfNeeded runs the step-D JSON-to-SQLite migration exactly once,
// following the CLAUDE.md "Göç algoritması" recipe:
//
//  1. trigger: schema_version empty AND a legacy data/db/*.json exists —
//     otherwise it is a fresh install (stamps schema_version) or already
//     migrated (no-op).
//  2. every legacy file is backed up to *.json.bak.<RFC3339> first.
//  3. a single transaction: the collections are copied (see migration.go),
//     validated, then schema_version is stamped and committed. Any error
//     rolls back; the JSON files are never modified, so the migration is
//     simply retried on the next start.
//  4. fields are copied verbatim; audit chain seq/prev_hash/hash are
//     preserved as-is and never recomputed.
func (s *Store) migrateIfNeeded(dataDir string) error {
	var version sql.NullInt64
	err := s.db.QueryRow(`SELECT version FROM schema_version LIMIT 1`).Scan(&version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("db: read schema_version: %w", err)
	}
	if version.Valid {
		return nil
	}

	if !s.legacyJSONPresent() {
		if _, err := s.db.Exec(`INSERT INTO schema_version (version) VALUES (?)`, schemaVersion); err != nil {
			return fmt.Errorf("db: stamp schema_version: %w", err)
		}
		return nil
	}
	return s.migrateJSON(dataDir)
}

// legacyJSONPresent reports whether any legacy collection file exists.
func (s *Store) legacyJSONPresent() bool {
	for _, name := range jsonCollections {
		if _, err := os.Stat(filepath.Join(s.dir, name)); err == nil {
			return true
		}
	}
	return false
}

// loadCollection reads one legacy JSON file; missing files decode to nil.
// A parse error aborts the migration with a clear message — unlike the old
// loader (which silently ignored corrupt files), dropping a user database
// would be destructive here.
func loadCollection[T any](dir, name string) ([]T, error) {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("db: read %s: %w", name, err)
	}
	var out []T
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("db: parse %s: %w", name, err)
	}
	return out, nil
}

// backupLegacyCollections copies every existing collection file to
// <name>.bak.<RFC3339> (raw bytes are kept until the admin deletes them).
func backupLegacyCollections(dir string) error {
	ts := time.Now().UTC().Format(time.RFC3339)
	for _, name := range jsonCollections {
		src := filepath.Join(dir, name)
		data, err := os.ReadFile(src)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("db: backup %s: %w", name, err)
		}
		if err := os.WriteFile(src+".bak."+ts, data, 0600); err != nil {
			return fmt.Errorf("db: backup %s: %w", name, err)
		}
	}
	return nil
}
