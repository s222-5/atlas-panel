package db

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/atlas-panel/atlas/internal/models"
)

// migrateJSON performs the one-time legacy import inside a single
// transaction (recipe step 3): copy users, sessions, root_sessions,
// undo_entries, audit_logs, snippets, then validate (step 5), index the
// blobs inventory (step 6), stamp schema_version and commit.
// Exclusivity with rescue comes from the data-dir flock held by both panel
// and rescue, so no other process can touch the database (or the JSON files)
// while this runs.
func (s *Store) migrateJSON(dataDir string) error {
	users, err := loadCollection[models.User](s.dir, "users.json")
	if err != nil {
		return err
	}
	sessions, err := loadCollection[models.Session](s.dir, "sessions.json")
	if err != nil {
		return err
	}
	rootSess, err := loadCollection[models.RootSession](s.dir, "root_sessions.json")
	if err != nil {
		return err
	}
	undoEntries, err := loadCollection[models.UndoEntry](s.dir, "undo_entries.json")
	if err != nil {
		return err
	}
	auditLogs, err := loadCollection[models.AuditLog](s.dir, "audit_log.json")
	if err != nil {
		return err
	}
	snippets, err := loadCollection[models.Snippet](s.dir, "snippets.json")
	if err != nil {
		return err
	}

	if err := backupLegacyCollections(s.dir); err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("db: begin migration: %w", err)
	}
	rollback := func(err error) error {
		_ = tx.Rollback()
		return err
	}

	for _, u := range users {
		if err := insertUser(tx, u); err != nil {
			return rollback(fmt.Errorf("db: migrate users: %w", err))
		}
	}
	for _, se := range sessions {
		if err := insertSession(tx, se); err != nil {
			return rollback(fmt.Errorf("db: migrate sessions: %w", err))
		}
	}
	for _, rs := range rootSess {
		if err := insertRoot(tx, rs); err != nil {
			return rollback(fmt.Errorf("db: migrate root sessions: %w", err))
		}
	}
	for _, e := range undoEntries {
		if err := insertUndo(tx, e); err != nil {
			return rollback(fmt.Errorf("db: migrate undo entries: %w", err))
		}
	}
	for _, e := range auditLogs {
		if err := insertAudit(tx, e); err != nil {
			return rollback(fmt.Errorf("db: migrate audit logs: %w", err))
		}
	}
	for _, sn := range snippets {
		if err := insertSnippet(tx, sn); err != nil {
			return rollback(fmt.Errorf("db: migrate snippets: %w", err))
		}
	}

	// Pre-commit validation: row counts must match the JSON lengths.
	wants := map[string]int64{
		"users":         int64(len(users)),
		"sessions":      int64(len(sessions)),
		"root_sessions": int64(len(rootSess)),
		"undo_entries":  int64(len(undoEntries)),
		"audit_logs":    int64(len(auditLogs)),
		"snippets":      int64(len(snippets)),
	}
	for table, want := range wants {
		var got int64
		if err := tx.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&got); err != nil {
			return rollback(fmt.Errorf("db: validate %s: %w", table, err))
		}
		if got != want {
			return rollback(fmt.Errorf("db: validate %s: got %d rows, want %d", table, got, want))
		}
	}

	// The audit chain must verify over the migrated rows before commit.
	if err := verifyAuditChain(auditLogs); err != nil {
		return rollback(fmt.Errorf("db: %w", err))
	}

	// Blob inventory from the on-disk content-addressed layout.
	if err := indexBlobs(tx, dataDir); err != nil {
		return rollback(fmt.Errorf("db: index blobs: %w", err))
	}

	if _, err := tx.Exec(`INSERT INTO schema_version (version) VALUES (?)`, schemaVersion); err != nil {
		return rollback(fmt.Errorf("db: stamp schema_version: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: commit migration: %w", err)
	}
	return nil
}

// indexBlobs walks data/undo/<first-two-hex>/<sha256> (undo.BlobStore layout)
// and records each file in the blobs index table. Unknown file names are
// skipped; content-addressed blob files stay on disk untouched.
func indexBlobs(tx *sql.Tx, dataDir string) error {
	blobDir := filepath.Join(dataDir, "undo")
	return filepath.WalkDir(blobDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		hash := filepath.Base(path)
		if len(hash) != 64 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		_, err = tx.Exec(`INSERT OR IGNORE INTO blobs (blob_hash, size_bytes, created_at)
			VALUES (?,?,?)`, hash, info.Size(), fmtTime(info.ModTime()))
		return err
	})
}
