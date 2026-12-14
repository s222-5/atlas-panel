// Package undo provides the content-addressed blob store and undo engine.
package undo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/filemanager"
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
	fileHistory     func(string) (FileHistory, error)
	mutations       sync.Mutex
}

// ServiceReverser applies the inverse service action (design doc §10).
type ServiceReverser func(ctx context.Context, unit, action string) error

// FileHistory operates with the original audit owner's filesystem authority.
type FileHistory interface {
	UndoConflict(*models.UndoEntry) (*Conflict, error)
	UndoFile(*models.UndoEntry, []byte, bool, ResolutionStrategy) error
}

func (e *Engine) SetFileHistory(resolve func(string) (FileHistory, error)) {
	e.fileHistory = resolve
}

func (e *Engine) historyFor(entry *models.UndoEntry) (FileHistory, error) {
	event, err := e.store.GetAuditLogByID(entry.AuditLogID)
	if err != nil {
		return nil, err
	}
	return e.fileHistory(event.UserID)
}

func (e *Engine) detectConflict(entry *models.UndoEntry) (*Conflict, error) {
	if e.fileHistory == nil || entry.Type == models.UndoServiceToggle {
		return DetectConflict(entry)
	}
	history, err := e.historyFor(entry)
	if err != nil {
		return nil, err
	}
	return history.UndoConflict(entry)
}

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

// RecordFileCreate records a legacy path-only create. New writers should use
// RecordWrittenFileCreate so undo can verify the created contents.
func (e *Engine) RecordFileCreate(auditLogID, filePath string) error {
	return e.RecordFileCreates(auditLogID, []string{filePath})
}

// RecordWrittenFileCreate retains the digest of the bytes actually written.
func (e *Engine) RecordWrittenFileCreate(auditID, path, hash string) error {
	return e.RecordWrittenFileCreates(auditID, []filemanager.CreatedFile{{Path: path, SHA256: hash}})
}

// RecordWrittenFileCreates records one atomic batch using digests captured by
// the original writes. Reading the paths here would mistake a later edit for
// the original operation's output.
func (e *Engine) RecordWrittenFileCreates(auditID string, files []filemanager.CreatedFile) error {
	now := time.Now()
	entries := make([]models.UndoEntry, 0, len(files))
	for _, file := range files {
		digest, err := hex.DecodeString(file.SHA256)
		if err != nil || len(digest) != sha256.Size || file.Path == "" {
			return errors.New("undo: invalid created-file content evidence")
		}
		entries = append(entries, models.UndoEntry{
			ID: models.GenerateID(), AuditLogID: auditID, Type: models.UndoFileCreate,
			OriginalPath: file.Path, Metadata: map[string]string{"after_sha256": hex.EncodeToString(digest)},
			CreatedAt: now, ExpiresAt: now.Add(e.retention),
		})
	}
	return e.store.CreateUndoEntries(entries)
}

// RecordFileCreates retains support for older callers without content evidence.
// These entries require explicit force because their contents cannot be checked.
func (e *Engine) RecordFileCreates(auditLogID string, paths []string) error {
	now := time.Now()
	entries := make([]models.UndoEntry, 0, len(paths))
	for _, path := range paths {
		entries = append(entries, models.UndoEntry{ID: models.GenerateID(), AuditLogID: auditLogID, Type: models.UndoFileCreate, OriginalPath: path, CreatedAt: now, ExpiresAt: now.Add(e.retention)})
	}
	return e.store.CreateUndoEntries(entries)
}

// RecordFileModify stores the original content before modification.
func (e *Engine) RecordFileModify(auditLogID, filePath string, originalContent []byte, originalMode os.FileMode, originalUID, originalGID int) error {
	return e.RecordFileModifyAfter(auditLogID, filePath, originalContent, originalMode, originalUID, originalGID, "")
}

func (e *Engine) RecordFileModifyAfter(auditLogID, filePath string, originalContent []byte, originalMode os.FileMode, originalUID, originalGID int, afterHash string) error {
	e.mutations.Lock()
	defer e.mutations.Unlock()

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
		Metadata:       map[string]string{"after_sha256": afterHash},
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
	e.mutations.Lock()
	defer e.mutations.Unlock()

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
	e.mutations.Lock()
	defer e.mutations.Unlock()
	return e.undo(undoEntryID, ResolutionForce)
}

func (e *Engine) undo(undoEntryID string, strategy ResolutionStrategy) error {
	entry, err := e.store.GetUndoEntry(undoEntryID)
	if err != nil {
		return fmt.Errorf("undo: get entry: %w", err)
	}
	if !time.Now().Before(entry.ExpiresAt) {
		return db.ErrNotFound
	}
	if entry.Undone {
		return ErrAlreadyUndone
	}

	if strategy != ResolutionForce {
		c, err := e.detectConflict(entry)
		if err != nil {
			return err
		}
		if c != nil {
			return &ConflictError{Conflict: c}
		}
	}
	if e.fileHistory != nil && entry.Type != models.UndoServiceToggle {
		history, err := e.historyFor(entry)
		if err != nil {
			return err
		}
		var data []byte
		if entry.Type == models.UndoFileModify || entry.Type == models.UndoFileDelete {
			data, err = e.blobStore.Retrieve(entry.BackupBlobHash)
			if err != nil {
				return err
			}
		}
		if err := history.UndoFile(entry, data, false, strategy); err != nil {
			return err
		}
		return e.store.MarkUndone(undoEntryID)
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
	e.mutations.Lock()
	defer e.mutations.Unlock()

	removed, err := e.store.CleanExpiredUndoEntries()
	if err != nil {
		return 0, 0, err
	}

	refs, err := e.store.ActiveBlobHashes()
	if err != nil {
		return removed, 0, err
	}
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
	case models.UndoFileCreate, models.UndoFileModify:
		// The file should exist and we can check if it was modified further.
		info, err := os.Lstat(entry.OriginalPath)
		if os.IsNotExist(err) {
			return &Conflict{Type: ConflictDeletedSince, Message: "file no longer exists"}, nil
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return &Conflict{Type: ConflictReplacedSince, Message: "file type changed"}, nil
		}
		expected := entry.Metadata["after_sha256"]
		if entry.Type == models.UndoFileCreate {
			if expected == "" {
				expected = entry.Metadata["after_blob_hash"]
			}
			if expected == "" {
				return &Conflict{Type: ConflictModifiedSince, Message: "created-file content was not recorded; cannot verify that the file is unchanged"}, nil
			}
		} else if expected == "" {
			expected = entry.BackupBlobHash
		}
		f, err := os.Open(entry.OriginalPath)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, f); err != nil {
			return nil, err
		}
		currentHash := hex.EncodeToString(digest.Sum(nil))
		if expected != "" && currentHash != expected {
			return &Conflict{
				Type:         ConflictModifiedSince,
				OriginalHash: expected,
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
	AffectedPaths []string          `json:"affected_paths,omitempty"`
	UndoEntry     *models.UndoEntry `json:"undo_entry"`
	AuditLog      *models.AuditLog  `json:"audit_log,omitempty"`
	Conflict      *Conflict         `json:"conflict,omitempty"`
	RootRequired  bool              `json:"root_required"`
	Redoable      bool              `json:"redoable"`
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

// AuditAction describes the action the audit view can offer for a visible entry.
func (e *Engine) AuditAction(auditID string) string {
	entry, err := e.store.GetUndoEntryByAuditLog(auditID)
	if err != nil || !time.Now().Before(entry.ExpiresAt) {
		return ""
	}
	if !entry.Undone {
		return "undo"
	}
	if redoable(entry) {
		return "redo"
	}
	return ""
}

// previewItem builds a PreviewItem for one entry + its audit record.
func (e *Engine) previewItem(entry *models.UndoEntry, al *models.AuditLog) (*PreviewItem, error) {
	item := &PreviewItem{
		UndoEntry:    entry,
		AuditLog:     al,
		RootRequired: entry.Type == models.UndoServiceToggle,
		Redoable:     redoable(entry),
	}
	if !entry.Undone {
		entries, err := e.store.ActiveUndoEntriesForAudit(entry.AuditLogID)
		if err != nil {
			return nil, err
		}
		for _, affected := range entries {
			if len(entries) > 1 {
				item.AffectedPaths = append(item.AffectedPaths, affected.OriginalPath)
			}
			if item.Conflict != nil {
				continue
			}
			conflict, err := e.detectConflict(affected)
			if err != nil {
				return nil, err
			}
			if conflict != nil {
				item.Conflict = conflict
			}
		}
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
	if !time.Now().Before(entry.ExpiresAt) {
		return nil, db.ErrNotFound
	}
	return e.previewItem(entry, al)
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
		if !time.Now().Before(entry.ExpiresAt) || !canAccess(actor, &a) {
			continue
		}
		item, err := e.previewItem(entry, &a)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, nil
}

// sameFileHistory limits a cascade to the paths of the original file action.
func sameFileHistory(target, entry *models.UndoEntry) bool {
	if target.Type == models.UndoServiceToggle || entry.Type == models.UndoServiceToggle {
		return false
	}
	for _, base := range []string{target.OriginalPath, target.NewPath} {
		for _, path := range []string{entry.OriginalPath, entry.NewPath} {
			if base != "" && path != "" && (filepath.Clean(base) == filepath.Clean(path)) {
				return true
			}
		}
	}
	return false
}

// buildUndoPlan returns the ordered list of entries to execute for the
// requested resolution strategy. Each step validates its resulting input state.
func (e *Engine) buildUndoPlan(actor Actor, target *models.UndoEntry, strategy ResolutionStrategy) ([]*models.UndoEntry, error) {
	plan, err := e.store.ActiveUndoEntriesForAudit(target.AuditLogID)
	if err != nil {
		return nil, err
	}
	if strategy == ResolutionCascade {
		al, err := e.store.GetAuditLogByID(target.AuditLogID)
		if err != nil {
			return nil, err
		}
		for _, a := range e.store.AllAuditLogs() {
			if a.Seq <= al.Seq || !canAccess(actor, &a) {
				continue
			}
			entries, err := e.store.ActiveUndoEntriesForAudit(a.ID)
			if err != nil {
				return nil, err
			}
			for _, entry := range entries {
				if slices.ContainsFunc(plan, func(earlier *models.UndoEntry) bool { return sameFileHistory(earlier, entry) }) {
					plan = append(plan, entry)
				}
			}
		}
	}
	if strategy == ResolutionCancel && len(plan) > 1 {
		for _, entry := range plan {
			conflict, err := e.detectConflict(entry)
			if err != nil {
				return nil, err
			}
			if conflict != nil {
				return nil, &ConflictError{Conflict: conflict}
			}
		}
	}
	slices.Reverse(plan)
	return plan, nil
}

// UndoByAuditLog undoes the entry linked to auditLogID according to the
// resolution strategy and returns the executed entry IDs in order.
func (e *Engine) UndoByAuditLog(actor Actor, auditLogID string, strategy ResolutionStrategy) ([]string, error) {
	e.mutations.Lock()
	defer e.mutations.Unlock()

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
	if !time.Now().Before(target.ExpiresAt) {
		return nil, db.ErrNotFound
	}
	if target.Undone {
		return nil, ErrAlreadyUndone
	}

	plan, err := e.buildUndoPlan(actor, target, strategy)
	if err != nil {
		return nil, err
	}

	var done []string
	for _, en := range plan {
		if err := e.undo(en.ID, strategy); err != nil {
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
	e.mutations.Lock()
	defer e.mutations.Unlock()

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
	if !time.Now().Before(entry.ExpiresAt) {
		return "", db.ErrNotFound
	}
	if !entry.Undone {
		return "", ErrNotUndone
	}

	if e.fileHistory != nil && entry.Type != models.UndoServiceToggle {
		if !redoable(entry) {
			return "", ErrRedoUnsupported
		}
		history, err := e.historyFor(entry)
		if err != nil {
			return "", err
		}
		var data []byte
		switch entry.Type {
		case models.UndoFileCreate:
			data, err = e.blobStore.Retrieve(entry.Metadata["after_blob_hash"])
		case models.UndoFileDelete:
			data, err = e.blobStore.Retrieve(entry.BackupBlobHash)
		}
		if err != nil {
			return "", err
		}
		if err := history.UndoFile(entry, data, true, ResolutionCancel); err != nil {
			return "", err
		}
		if err := e.store.MarkRedone(entry.ID); err != nil {
			return "", err
		}
		return entry.ID, nil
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
		file, err := os.CreateTemp(filepath.Dir(entry.OriginalPath), ".atlas-redo-*")
		if err != nil {
			return "", err
		}
		defer os.Remove(file.Name())
		_, writeErr := file.Write(data)
		if writeErr == nil {
			writeErr = file.Chmod(mode)
		}
		closeErr := file.Close()
		if writeErr != nil {
			return "", writeErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if err := filemanager.RenameNoReplace(file.Name(), entry.OriginalPath); err != nil {
			if os.IsExist(err) {
				return "", &ConflictError{Conflict: &Conflict{Type: ConflictReplacedSince, Message: "destination already exists"}}
			}
			return "", err
		}

	case models.UndoFileDelete:
		file, err := os.Open(entry.OriginalPath)
		if err == nil {
			h := sha256.New()
			_, err = io.Copy(h, file)
			file.Close()
			if err != nil {
				return "", err
			}
			if hex.EncodeToString(h.Sum(nil)) != entry.BackupBlobHash {
				return "", &ConflictError{Conflict: &Conflict{Type: ConflictModifiedSince, Message: "restored file has changed since undo"}}
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if err := os.Remove(entry.OriginalPath); err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("undo: re-remove deleted file: %w", err)
		}

	case models.UndoFileRename:
		if _, err := os.Stat(entry.OriginalPath); err != nil {
			return "", fmt.Errorf("undo: redo rename: source missing: %w", err)
		}
		if err := filemanager.RenameNoReplace(entry.OriginalPath, entry.NewPath); err != nil {
			if os.IsExist(err) {
				return "", &ConflictError{Conflict: &Conflict{Type: ConflictReplacedSince, Message: "rename destination already exists"}}
			}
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
