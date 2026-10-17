package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

const undoColumns = `id, audit_log_id, type, original_path, new_path,
	backup_blob_hash, original_mode, original_uid, original_gid, metadata,
	created_at, expires_at, undone`

func scanUndo(sc rowScanner) (models.UndoEntry, error) {
	var e models.UndoEntry
	var mode, uid, gid int64
	var meta, created, expires string
	var undone int
	err := sc.Scan(&e.ID, &e.AuditLogID, &e.Type, &e.OriginalPath,
		&e.NewPath, &e.BackupBlobHash, &mode, &uid, &gid, &meta,
		&created, &expires, &undone)
	if err != nil {
		return e, err
	}
	e.OriginalMode = os.FileMode(uint32(mode))
	e.OriginalUID = int(uid)
	e.OriginalGID = int(gid)
	e.Metadata = decodeMap(meta)
	e.CreatedAt = parseTime(created)
	e.ExpiresAt = parseTime(expires)
	e.Undone = undone != 0
	return e, nil
}

func insertUndo(ex execer, e models.UndoEntry) error {
	_, err := ex.Exec(`INSERT INTO undo_entries (`+undoColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.AuditLogID, string(e.Type), e.OriginalPath, e.NewPath,
		e.BackupBlobHash, int64(e.OriginalMode), e.OriginalUID, e.OriginalGID,
		jsonMap(e.Metadata), fmtTime(e.CreatedAt), fmtTime(e.ExpiresAt),
		btoi(e.Undone))
	return err
}

func (s *Store) CreateUndoEntry(entry models.UndoEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := insertUndo(s.db, entry); err != nil {
		return fmt.Errorf("db: create undo: %w", err)
	}
	return nil
}

func (s *Store) GetUndoEntry(id string) (*models.UndoEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, err := scanUndo(s.db.QueryRow(`SELECT `+undoColumns+` FROM undo_entries WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: get undo: %w", err)
	}
	return &e, nil
}

// GetUndoEntryByAuditLog returns the undo entry linked to an audit log ID.
func (s *Store) GetUndoEntryByAuditLog(auditLogID string) (*models.UndoEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, err := scanUndo(s.db.QueryRow(`SELECT `+undoColumns+`
		FROM undo_entries WHERE audit_log_id = ? ORDER BY rowid LIMIT 1`, auditLogID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: undo by audit: %w", err)
	}
	return &e, nil
}

func (s *Store) setUndone(id string, undone bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`UPDATE undo_entries SET undone = ? WHERE id = ?`,
		btoi(undone), id))
	if err != nil {
		return fmt.Errorf("db: mark undo: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// MarkRedone clears the Undone flag (used after a successful redo).
func (s *Store) MarkRedone(id string) error {
	return s.setUndone(id, false)
}

// MarkUndone sets the Undone flag (used after a successful undo).
func (s *Store) MarkUndone(id string) error {
	return s.setUndone(id, true)
}

func (s *Store) ListUndoEntries(page, pageSize int) ([]models.UndoEntry, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if pageSize <= 0 {
		pageSize = 50
	}
	if page <= 0 {
		page = 1
	}

	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM undo_entries`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("db: undo count: %w", err)
	}

	offset := (page - 1) * pageSize
	rows, err := s.db.Query(`SELECT `+undoColumns+`
		FROM undo_entries ORDER BY rowid DESC LIMIT ? OFFSET ?`, pageSize, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("db: undo list: %w", err)
	}
	defer rows.Close()

	var out []models.UndoEntry
	for rows.Next() {
		e, err := scanUndo(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("db: undo list: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("db: undo list: %w", err)
	}
	return out, total, nil
}

func (s *Store) CleanExpiredUndoEntries() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`DELETE FROM undo_entries
		WHERE expires_at <> ? AND expires_at < ?`, zeroTimeText, fmtTime(time.Now()))
	if err != nil {
		return 0, fmt.Errorf("db: clean undo: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("db: clean undo: %w", err)
	}
	return int(n), nil
}

// ActiveBlobHashes returns the set of blob hashes still referenced by
// non-expired, non-undone undo entries (used by garbage collection).
func (s *Store) ActiveBlobHashes() map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT backup_blob_hash FROM undo_entries
		WHERE backup_blob_hash <> '' AND undone = 0`)
	if err != nil {
		return map[string]bool{}
	}
	defer rows.Close()

	refs := make(map[string]bool)
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return map[string]bool{}
		}
		refs[h] = true
	}
	return refs
}
