// Package undo provides the content-addressed blob store and undo engine.
package undo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// ---------------------------------------------------------------------------
// BlobStore — content-addressed file storage
// ---------------------------------------------------------------------------

// BlobStore stores file content indexed by SHA-256 hash.
type BlobStore struct {
	baseDir string
}

// NewBlobStore creates a blob store under baseDir/objects/.
func NewBlobStore(baseDir string) (*BlobStore, error) {
	objDir := filepath.Join(baseDir, "objects")
	if err := os.MkdirAll(objDir, 0700); err != nil {
		return nil, fmt.Errorf("undo: create blob dir: %w", err)
	}
	return &BlobStore{baseDir: baseDir}, nil
}

func (bs *BlobStore) blobPath(hash string) string {
	if len(hash) < 2 {
		return filepath.Join(bs.baseDir, "objects", hash)
	}
	return filepath.Join(bs.baseDir, "objects", hash[:2], hash[2:])
}

// Store writes data and returns its SHA-256 hash. Deduplicates automatically.
func (bs *BlobStore) Store(data []byte) (string, error) {
	h := sha256.Sum256(data)
	hash := hex.EncodeToString(h[:])

	path := bs.blobPath(hash)
	if _, err := os.Stat(path); err == nil {
		return hash, nil // already exists (dedup)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("undo: mkdir %s: %w", dir, err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return "", fmt.Errorf("undo: write blob: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("undo: rename blob: %w", err)
	}
	return hash, nil
}

// Retrieve reads a blob by its hash.
func (bs *BlobStore) Retrieve(hash string) ([]byte, error) {
	return os.ReadFile(bs.blobPath(hash))
}

// Delete removes a blob.
func (bs *BlobStore) Delete(hash string) error {
	return os.Remove(bs.blobPath(hash))
}

// Exists checks if a blob exists.
func (bs *BlobStore) Exists(hash string) bool {
	_, err := os.Stat(bs.blobPath(hash))
	return err == nil
}

// Size returns the size of a blob in bytes.
func (bs *BlobStore) Size(hash string) (int64, error) {
	info, err := os.Stat(bs.blobPath(hash))
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// TotalSize calculates total storage used by all blobs.
func (bs *BlobStore) TotalSize() (int64, error) {
	var total int64
	objDir := filepath.Join(bs.baseDir, "objects")
	err := filepath.WalkDir(objDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// GarbageCollect removes blobs not in the referenced set.
func (bs *BlobStore) GarbageCollect(referencedHashes map[string]bool) (int64, error) {
	var freed int64
	objDir := filepath.Join(bs.baseDir, "objects")
	err := filepath.WalkDir(objDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		// Reconstruct hash from path: objects/xx/yyyy...
		dir := filepath.Base(filepath.Dir(path))
		name := d.Name()
		hash := dir + name

		if !referencedHashes[hash] {
			info, _ := d.Info()
			if info != nil {
				freed += info.Size()
			}
			return os.Remove(path)
		}
		return nil
	})
	return freed, err
}

// ---------------------------------------------------------------------------
// Engine — undo transaction recorder and executor
// ---------------------------------------------------------------------------

// Engine records reversible operations and executes undo.
type Engine struct {
	store     *db.Store
	blobStore *BlobStore
	retention time.Duration
	maxSize   int64

	// serviceReverser applies the inverse service action. The panel wires
	// it to a root-mode IPC call; nil means service toggles cannot be undone.
	serviceReverser ServiceReverser
}

// ServiceReverser applies the inverse service action (design doc §10).
type ServiceReverser func(ctx context.Context, unit, action string) error

// NewEngine creates an undo engine.
func NewEngine(store *db.Store, blobStore *BlobStore) *Engine {
	return &Engine{
		store:     store,
		blobStore: blobStore,
		retention: 7 * 24 * time.Hour,     // 7 days default
		maxSize:   5 * 1024 * 1024 * 1024, // 5 GB default
	}
}

// SetRetention configures the retention policy.
func (e *Engine) SetRetention(days int, maxBytes int64) {
	e.retention = time.Duration(days) * 24 * time.Hour
	e.maxSize = maxBytes
}

// SetServiceReverser installs the hook used to reverse service_toggle
// entries. It is typically backed by a root-mode IPC call to the helper.
func (e *Engine) SetServiceReverser(fn ServiceReverser) {
	e.serviceReverser = fn
}

// RecordServiceToggle records a reversible service state change and returns
// the new undo entry's ID (empty on failure callers should log). before is
// the state observed prior to the change; it is stored for preview purposes.
// Actions without an inverse (restart) are rejected (design doc §10).
func (e *Engine) RecordServiceToggle(auditLogID, unit, action string, before models.ServiceUnit) (string, error) {
	inverse, ok := inverseServiceAction(action)
	if !ok {
		return "", fmt.Errorf("undo: action %q is not reversible", action)
	}
	now := time.Now()
	entry := models.UndoEntry{
		ID:           models.GenerateID(),
		AuditLogID:   auditLogID,
		Type:         models.UndoServiceToggle,
		OriginalPath: unit,
		Metadata: map[string]string{
			"unit":                 unit,
			"action":               action,
			"inverse_action":       inverse,
			"prev_active":          strconv.FormatBool(before.Active),
			"prev_unit_file_state": before.UnitFileState,
		},
		CreatedAt: now,
		ExpiresAt: now.Add(e.retention),
	}
	if err := e.store.CreateUndoEntry(entry); err != nil {
		return "", err
	}
	return entry.ID, nil
}

// inverseServiceAction maps a recorded action to its reversing action.
func inverseServiceAction(action string) (string, bool) {
	switch action {
	case "start":
		return "stop", true
	case "stop":
		return "start", true
	case "enable":
		return "disable", true
	case "disable":
		return "enable", true
	}
	return "", false
}

// RecordFileCreate records that a file was created (undo = delete it).
func (e *Engine) RecordFileCreate(auditLogID, filePath string) error {
	now := time.Now()
	entry := models.UndoEntry{
		ID:           models.GenerateID(),
		AuditLogID:   auditLogID,
		Type:         models.UndoFileCreate,
		OriginalPath: filePath,
		CreatedAt:    now,
		ExpiresAt:    now.Add(e.retention),
	}
	return e.store.CreateUndoEntry(entry)
}

// RecordFileModify stores the original content before modification.
func (e *Engine) RecordFileModify(auditLogID, filePath string, originalContent []byte, originalMode os.FileMode, originalUID, originalGID int) error {
	hash, err := e.blobStore.Store(originalContent)
	if err != nil {
		return fmt.Errorf("undo: store blob: %w", err)
	}
	now := time.Now()
	entry := models.UndoEntry{
		ID:             models.GenerateID(),
		AuditLogID:     auditLogID,
		Type:           models.UndoFileModify,
		OriginalPath:   filePath,
		BackupBlobHash: hash,
		OriginalMode:   originalMode,
		OriginalUID:    originalUID,
		OriginalGID:    originalGID,
		CreatedAt:      now,
		ExpiresAt:      now.Add(e.retention),
	}
	return e.store.CreateUndoEntry(entry)
}

// RecordFileDelete stores the deleted file's content for restoration.
func (e *Engine) RecordFileDelete(auditLogID, filePath string, originalContent []byte, originalMode os.FileMode, originalUID, originalGID int) error {
	hash, err := e.blobStore.Store(originalContent)
	if err != nil {
		return fmt.Errorf("undo: store blob: %w", err)
	}
	now := time.Now()
	entry := models.UndoEntry{
		ID:             models.GenerateID(),
		AuditLogID:     auditLogID,
		Type:           models.UndoFileDelete,
		OriginalPath:   filePath,
		BackupBlobHash: hash,
		OriginalMode:   originalMode,
		OriginalUID:    originalUID,
		OriginalGID:    originalGID,
		CreatedAt:      now,
		ExpiresAt:      now.Add(e.retention),
	}
	return e.store.CreateUndoEntry(entry)
}

// RecordFileRename records a rename operation.
func (e *Engine) RecordFileRename(auditLogID, oldPath, newPath string) error {
	now := time.Now()
	entry := models.UndoEntry{
		ID:           models.GenerateID(),
		AuditLogID:   auditLogID,
		Type:         models.UndoFileRename,
		OriginalPath: oldPath,
		NewPath:      newPath,
		CreatedAt:    now,
		ExpiresAt:    now.Add(e.retention),
	}
	return e.store.CreateUndoEntry(entry)
}

// RecordChmod records a permission change.
func (e *Engine) RecordChmod(auditLogID, filePath string, originalMode os.FileMode) error {
	now := time.Now()
	entry := models.UndoEntry{
		ID:           models.GenerateID(),
		AuditLogID:   auditLogID,
		Type:         models.UndoChmod,
		OriginalPath: filePath,
		OriginalMode: originalMode,
		CreatedAt:    now,
		ExpiresAt:    now.Add(e.retention),
	}
	return e.store.CreateUndoEntry(entry)
}

// RecordChown records an ownership change.
func (e *Engine) RecordChown(auditLogID, filePath string, originalUID, originalGID int) error {
	now := time.Now()
	entry := models.UndoEntry{
		ID:           models.GenerateID(),
		AuditLogID:   auditLogID,
		Type:         models.UndoChown,
		OriginalPath: filePath,
		OriginalUID:  originalUID,
		OriginalGID:  originalGID,
		CreatedAt:    now,
		ExpiresAt:    now.Add(e.retention),
	}
	return e.store.CreateUndoEntry(entry)
}

// Undo executes the inverse operation for the given undo entry.
func (e *Engine) Undo(undoEntryID string) error {
	entry, err := e.store.GetUndoEntry(undoEntryID)
	if err != nil {
		return fmt.Errorf("undo: get entry: %w", err)
	}
	if entry.Undone {
		return ErrAlreadyUndone
	}

	switch entry.Type {
	case models.UndoFileCreate:
		// Undo create = delete the file.
		if err := os.Remove(entry.OriginalPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("undo: remove created file: %w", err)
		}

	case models.UndoFileModify:
		// Undo modify = restore original content and permissions.
		data, err := e.blobStore.Retrieve(entry.BackupBlobHash)
		if err != nil {
			return fmt.Errorf("undo: retrieve blob: %w", err)
		}
		if err := os.WriteFile(entry.OriginalPath, data, entry.OriginalMode); err != nil {
			return fmt.Errorf("undo: write original: %w", err)
		}
		_ = os.Chmod(entry.OriginalPath, entry.OriginalMode)
		_ = os.Chown(entry.OriginalPath, entry.OriginalUID, entry.OriginalGID)

	case models.UndoFileDelete:
		// Undo delete = restore the file.
		data, err := e.blobStore.Retrieve(entry.BackupBlobHash)
		if err != nil {
			return fmt.Errorf("undo: retrieve blob: %w", err)
		}
		dir := filepath.Dir(entry.OriginalPath)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("undo: create dir: %w", err)
		}
		if err := os.WriteFile(entry.OriginalPath, data, entry.OriginalMode); err != nil {
			return fmt.Errorf("undo: write restored: %w", err)
		}
		_ = os.Chmod(entry.OriginalPath, entry.OriginalMode)
		_ = os.Chown(entry.OriginalPath, entry.OriginalUID, entry.OriginalGID)

	case models.UndoFileRename:
		// Undo rename = rename back.
		if err := os.Rename(entry.NewPath, entry.OriginalPath); err != nil {
			return fmt.Errorf("undo: rename back: %w", err)
		}

	case models.UndoChmod:
		// Undo chmod = restore original permissions.
		if err := os.Chmod(entry.OriginalPath, entry.OriginalMode); err != nil {
			return fmt.Errorf("undo: chmod restore: %w", err)
		}

	case models.UndoChown:
		// Undo chown = restore original ownership.
		if err := os.Chown(entry.OriginalPath, entry.OriginalUID, entry.OriginalGID); err != nil {
			return fmt.Errorf("undo: chown restore: %w", err)
		}

	case models.UndoServiceToggle:
		// Undo service toggle = apply the recorded inverse action through
		// the injected reverser (a root-mode IPC call in production).
		if e.serviceReverser == nil {
			return errors.New("undo: service reverser not configured")
		}
		unit := entry.Metadata["unit"]
		inverse := entry.Metadata["inverse_action"]
		if unit == "" || inverse == "" {
			return errors.New("undo: service_toggle entry missing metadata")
		}
		if err := e.serviceReverser(context.Background(), unit, inverse); err != nil {
			return fmt.Errorf("undo: service %s %s: %w", inverse, unit, err)
		}

	default:
		return fmt.Errorf("undo: unsupported type %s", entry.Type)
	}

	return e.store.MarkUndone(undoEntryID)
}

// Cleanup removes expired entries and their blobs, then garbage collects.
func (e *Engine) Cleanup() (int, int64, error) {
	removed, err := e.store.CleanExpiredUndoEntries()
	if err != nil {
		return 0, 0, err
	}

	refs := e.store.ActiveBlobHashes()
	freed, err := e.blobStore.GarbageCollect(refs)
	if err != nil {
		return removed, 0, err
	}
	return removed, freed, nil
}

// ---------------------------------------------------------------------------
// Conflict detection
// ---------------------------------------------------------------------------

// ConflictType classifies what happened to a file since the undo entry was created.
type ConflictType string

const (
	ConflictModifiedSince ConflictType = "modified_since"
	ConflictDeletedSince  ConflictType = "deleted_since"
	ConflictReplacedSince ConflictType = "replaced_since"
)

// ResolutionStrategy determines how to handle an undo conflict.
type ResolutionStrategy string

const (
	ResolutionCancel  ResolutionStrategy = "cancel"
	ResolutionCascade ResolutionStrategy = "cascade" // undo all intermediate ops
	ResolutionForce   ResolutionStrategy = "force"   // force undo ignoring changes
)

// Conflict describes a conflict detected when attempting an undo.
type Conflict struct {
	Type         ConflictType `json:"type"`
	OriginalHash string       `json:"original_hash,omitempty"`
	CurrentHash  string       `json:"current_hash,omitempty"`
	Message      string       `json:"message"`
}

// DetectConflict checks whether the current file state conflicts with
// the undo entry's expectations.
func DetectConflict(entry *models.UndoEntry) (*Conflict, error) {
	switch entry.Type {
	case models.UndoFileCreate:
		// The file should still exist to undo a create.
		if _, err := os.Stat(entry.OriginalPath); os.IsNotExist(err) {
			return &Conflict{
				Type:    ConflictDeletedSince,
				Message: "file was already deleted since creation",
			}, nil
		}

	case models.UndoFileModify:
		// The file should exist and we can check if it was modified further.
		data, err := os.ReadFile(entry.OriginalPath)
		if os.IsNotExist(err) {
			return &Conflict{
				Type:    ConflictDeletedSince,
				Message: "file was deleted after modification",
			}, nil
		}
		if err != nil {
			return nil, err
		}
		h := sha256.Sum256(data)
		currentHash := hex.EncodeToString(h[:])
		// If current hash doesn't match what was there at modify time,
		// someone changed it again.
		if entry.BackupBlobHash != "" && currentHash != entry.BackupBlobHash {
			// This is expected — the backup is the ORIGINAL before modification.
			// But if someone modified it AGAIN after our recorded modification,
			// the current content differs from what our modification produced.
			// We can't perfectly detect this without storing the post-modify hash,
			// so we just flag it if current != backup (original).
			return &Conflict{
				Type:         ConflictModifiedSince,
				OriginalHash: entry.BackupBlobHash,
				CurrentHash:  currentHash,
				Message:      "file has been modified since the recorded operation",
			}, nil
		}

	case models.UndoFileDelete:
		// If someone recreated the file at the same path, that's a conflict.
		if _, err := os.Stat(entry.OriginalPath); err == nil {
			return &Conflict{
				Type:    ConflictReplacedSince,
				Message: "a new file exists at the deleted file's path",
			}, nil
		}

	case models.UndoFileRename:
		// The file should be at NewPath to undo the rename.
		if _, err := os.Stat(entry.NewPath); os.IsNotExist(err) {
			return &Conflict{
				Type:    ConflictDeletedSince,
				Message: "renamed file no longer exists at new path",
			}, nil
		}
		// Check if something exists at the original path already.
		if _, err := os.Stat(entry.OriginalPath); err == nil {
			return &Conflict{
				Type:    ConflictReplacedSince,
				Message: "a file already exists at the original path",
			}, nil
		}
	}

	return nil, nil // no conflict
}

// ---------------------------------------------------------------------------
// Authorization, preview, batch undo & redo (design doc §10)
// ---------------------------------------------------------------------------

// Actor identifies the caller performing an undo/redo operation.
type Actor struct {
	UserID      string
	Username    string
	IsSuperuser bool
}

// Sentinel errors returned by the high-level preview/undo/redo API.
var (
	// ErrForbidden is returned when the actor may not touch the entry.
	ErrForbidden = errors.New("undo: permission denied")
	// ErrRedoUnsupported is returned when an entry type (or state) cannot
	// be redone. file_modify, chmod and chown are undo-only by design.
	ErrRedoUnsupported = errors.New("undo: operation cannot be redone")
	// ErrNotUndone is returned when Redo is called on a live entry.
	ErrNotUndone = errors.New("undo: entry has not been undone")
	// ErrAlreadyUndone is returned when Undo is called twice on one entry.
	ErrAlreadyUndone = errors.New("undo: already undone")
)

// ConflictError wraps a detected filesystem conflict so callers can map it
// to HTTP 409 (or its CLI equivalent).
type ConflictError struct {
	Conflict *Conflict
}

func (e *ConflictError) Error() string {
	return "undo: conflict: " + e.Conflict.Message
}

// canAccess reports whether the actor may inspect/undo the entry: the
// operator who performed the original operation, or any superuser.
func canAccess(actor Actor, auditLog *models.AuditLog) bool {
	if actor.IsSuperuser {
		return true
	}
	return actor.UserID != "" && auditLog != nil && auditLog.UserID == actor.UserID
}

// PreviewItem describes what undoing one audit entry would do.
type PreviewItem struct {
	UndoEntry    *models.UndoEntry `json:"undo_entry"`
	AuditLog     *models.AuditLog  `json:"audit_log,omitempty"`
	Conflict     *Conflict         `json:"conflict,omitempty"`
	RootRequired bool              `json:"root_required"`
	Redoable     bool              `json:"redoable"`
}

// redoable reports whether Redo would succeed for the entry. file_create is
// redoable only when an after-content blob was captured at record time.
func redoable(entry *models.UndoEntry) bool {
	switch entry.Type {
	case models.UndoServiceToggle, models.UndoFileDelete, models.UndoFileRename:
		return true
	case models.UndoFileCreate:
		return entry.Metadata["after_blob_hash"] != ""
	default:
		return false
	}
}

// previewItem builds a PreviewItem for one entry + its audit record.
func previewItem(entry *models.UndoEntry, al *models.AuditLog) (*PreviewItem, error) {
	item := &PreviewItem{
		UndoEntry:    entry,
		AuditLog:     al,
		RootRequired: entry.Type == models.UndoServiceToggle,
		Redoable:     redoable(entry),
	}
	if !entry.Undone {
		conflict, err := DetectConflict(entry)
		if err != nil {
			return nil, err
		}
		item.Conflict = conflict
	}
	return item, nil
}

// PreviewByAuditLog returns the preview for a single undo entry.
func (e *Engine) PreviewByAuditLog(actor Actor, auditLogID string) (*PreviewItem, error) {
	al, err := e.store.GetAuditLogByID(auditLogID)
	if err != nil {
		return nil, err
	}
	entry, err := e.store.GetUndoEntryByAuditLog(auditLogID)
	if err != nil {
		return nil, err
	}
	if !canAccess(actor, al) {
		return nil, ErrForbidden
	}
	return previewItem(entry, al)
}

// PreviewSince lists previews for all undo entries created at or after
// since, in chronological order. Entries the actor cannot access are
// silently skipped (a personal feed, §17).
func (e *Engine) PreviewSince(actor Actor, since time.Time) ([]PreviewItem, error) {
	var out []PreviewItem
	for _, a := range e.store.AllAuditLogs() {
		if a.Timestamp.Before(since) {
			continue
		}
		entry, err := e.store.GetUndoEntryByAuditLog(a.ID)
		if err != nil {
			continue
		}
		if !canAccess(actor, &a) {
			continue
		}
		item, err := previewItem(entry, &a)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, nil
}

// entriesAfterAudit returns non-undone undo entries linked to audit records
// newer than the given one (chronological order).
func (e *Engine) entriesAfterAudit(auditLogID string) ([]*models.UndoEntry, error) {
	al, err := e.store.GetAuditLogByID(auditLogID)
	if err != nil {
		return nil, err
	}
	var out []*models.UndoEntry
	for _, a := range e.store.AllAuditLogs() {
		if a.Seq <= al.Seq {
			continue
		}
		entry, err := e.store.GetUndoEntryByAuditLog(a.ID)
		if err != nil || entry.Undone {
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}

// buildUndoPlan returns the ordered list of entries to execute for the
// requested resolution strategy, validating conflicts up front.
func (e *Engine) buildUndoPlan(target *models.UndoEntry, strategy ResolutionStrategy) ([]*models.UndoEntry, error) {
	checkConflicts := func(plan []*models.UndoEntry) ([]*models.UndoEntry, error) {
		for _, en := range plan {
			c, err := DetectConflict(en)
			if err != nil {
				return nil, err
			}
			if c != nil {
				return nil, &ConflictError{Conflict: c}
			}
		}
		return plan, nil
	}

	switch strategy {
	case ResolutionForce:
		return []*models.UndoEntry{target}, nil
	case ResolutionCascade:
		later, err := e.entriesAfterAudit(target.AuditLogID)
		if err != nil {
			return nil, err
		}
		return checkConflicts(append(later, target))
	default: // ResolutionCancel (and empty): refuse on conflict
		return checkConflicts([]*models.UndoEntry{target})
	}
}

// UndoByAuditLog undoes the entry linked to auditLogID according to the
// resolution strategy and returns the executed entry IDs in order.
func (e *Engine) UndoByAuditLog(actor Actor, auditLogID string, strategy ResolutionStrategy) ([]string, error) {
	al, err := e.store.GetAuditLogByID(auditLogID)
	if err != nil {
		return nil, err
	}
	target, err := e.store.GetUndoEntryByAuditLog(auditLogID)
	if err != nil {
		return nil, err
	}
	if !canAccess(actor, al) {
		return nil, ErrForbidden
	}
	if target.Undone {
		return nil, ErrAlreadyUndone
	}

	plan, err := e.buildUndoPlan(target, strategy)
	if err != nil {
		return nil, err
	}

	var done []string
	for _, en := range plan {
		if err := e.Undo(en.ID); err != nil {
			return done, err
		}
		done = append(done, en.ID)
	}
	return done, nil
}

// Redo re-applies the original operation for a previously undone entry.
// Supported: service_toggle, file_create (with after-content blob),
// file_delete and file_rename. file_modify/chmod/chown are undo-only
// (ErrRedoUnsupported).
func (e *Engine) Redo(ctx context.Context, actor Actor, auditLogID string) (string, error) {
	al, err := e.store.GetAuditLogByID(auditLogID)
	if err != nil {
		return "", err
	}
	entry, err := e.store.GetUndoEntryByAuditLog(auditLogID)
	if err != nil {
		return "", err
	}
	if !canAccess(actor, al) {
		return "", ErrForbidden
	}
	if !entry.Undone {
		return "", ErrNotUndone
	}

	switch entry.Type {
	case models.UndoServiceToggle:
		if e.serviceReverser == nil {
			return "", errors.New("undo: service reverser not configured")
		}
		unit := entry.Metadata["unit"]
		action := entry.Metadata["action"]
		if unit == "" || action == "" {
			return "", errors.New("undo: service_toggle entry missing metadata")
		}
		if err := e.serviceReverser(ctx, unit, action); err != nil {
			return "", fmt.Errorf("undo: redo service %s %s: %w", action, unit, err)
		}

	case models.UndoFileCreate:
		afterHash := entry.Metadata["after_blob_hash"]
		if afterHash == "" || !e.blobStore.Exists(afterHash) {
			return "", ErrRedoUnsupported
		}
		data, err := e.blobStore.Retrieve(afterHash)
		if err != nil {
			return "", fmt.Errorf("undo: retrieve after blob: %w", err)
		}
		mode := entry.OriginalMode
		if mode == 0 {
			mode = 0o600
		}
		if err := os.WriteFile(entry.OriginalPath, data, mode); err != nil {
			return "", fmt.Errorf("undo: recreate file: %w", err)
		}
		_ = os.Chmod(entry.OriginalPath, mode)

	case models.UndoFileDelete:
		if err := os.Remove(entry.OriginalPath); err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("undo: re-remove deleted file: %w", err)
		}

	case models.UndoFileRename:
		if _, err := os.Stat(entry.OriginalPath); err != nil {
			return "", fmt.Errorf("undo: redo rename: source missing: %w", err)
		}
		if err := os.Rename(entry.OriginalPath, entry.NewPath); err != nil {
			return "", fmt.Errorf("undo: redo rename: %w", err)
		}

	default:
		return "", fmt.Errorf("%w: %s", ErrRedoUnsupported, entry.Type)
	}

	if err := e.store.MarkRedone(entry.ID); err != nil {
		return "", err
	}
	return entry.ID, nil
}
