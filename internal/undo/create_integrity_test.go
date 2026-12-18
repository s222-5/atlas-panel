package undo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
)

func TestUndoLegacyCreateNeedsExplicitForce(t *testing.T) {
	e, _ := newTestEngine(t)
	event := auditEntry(t, audit.NewLogger(e.store), models.EventFileCreate, testUserID, testUsername)
	path := filepath.Join(t.TempDir(), "legacy.txt")
	if err := os.WriteFile(path, []byte("original content"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.RecordFileCreate(event.ID, path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("later content"), 0600); err != nil {
		t.Fatal(err)
	}
	actor := Actor{UserID: testUserID}
	preview, err := e.PreviewByAuditLog(actor, event.ID)
	if err != nil || preview.Conflict == nil {
		t.Fatalf("legacy preview must report missing content evidence: %+v, %v", preview, err)
	}
	for _, strategy := range []ResolutionStrategy{ResolutionCancel, ResolutionCascade} {
		done, err := e.UndoByAuditLog(actor, event.ID, strategy)
		var conflict *ConflictError
		if !errors.As(err, &conflict) || len(done) != 0 {
			t.Fatalf("legacy %s undo: done=%v err=%v", strategy, done, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "later content" {
			t.Fatalf("legacy contents changed: %q, %v", data, err)
		}
	}
	entry, err := e.store.GetUndoEntryByAuditLog(event.ID)
	if err != nil || entry.Undone {
		t.Fatalf("refused undo must remain retryable: %+v, %v", entry, err)
	}
	if done, err := e.UndoByAuditLog(actor, event.ID, ResolutionForce); err != nil || len(done) != 1 {
		t.Fatalf("explicit force must remain supported: %v, %v", done, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("forced undo did not remove the file: %v", err)
	}
}

func TestUndoCreatedFileConflictPreservesEntireBatch(t *testing.T) {
	e, _ := newTestEngine(t)
	event := auditEntry(t, audit.NewLogger(e.store), models.EventFileCreate, testUserID, testUsername)
	dir := t.TempDir()
	created := []filemanager.CreatedFile{
		{Path: filepath.Join(dir, "one.txt"), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("original")))},
		{Path: filepath.Join(dir, "two.txt"), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("original")))},
	}
	for _, file := range created {
		if err := os.WriteFile(file.Path, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.RecordWrittenFileCreates(event.ID, created); err != nil {
		t.Fatal(err)
	}
	// The first entry conflicts; reversing before preflight would delete the
	// second entry before discovering that conflict.
	if err := os.WriteFile(created[0].Path, []byte("edited later"), 0600); err != nil {
		t.Fatal(err)
	}
	actor := Actor{UserID: testUserID}
	preview, err := e.PreviewByAuditLog(actor, event.ID)
	if err != nil || preview.Conflict == nil || len(preview.AffectedPaths) != 2 {
		t.Fatalf("batch preview: %+v, %v", preview, err)
	}
	done, err := e.UndoByAuditLog(actor, event.ID, ResolutionCancel)
	var conflict *ConflictError
	if !errors.As(err, &conflict) || len(done) != 0 {
		t.Fatalf("batch conflict: done=%v err=%v", done, err)
	}
	for i, want := range []string{"edited later", "original"} {
		if data, err := os.ReadFile(created[i].Path); err != nil || string(data) != want {
			t.Fatalf("batch path %d changed: %q, %v", i, data, err)
		}
	}
	active, err := e.store.ActiveUndoEntriesForAudit(event.ID)
	if err != nil || len(active) != 2 {
		t.Fatalf("conflicted batch must remain active: %v, %v", active, err)
	}
	if err := os.WriteFile(created[0].Path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if done, err := e.UndoByAuditLog(actor, event.ID, ResolutionCancel); err != nil || len(done) != 2 {
		t.Fatalf("batch retry after restoring original contents: %v, %v", done, err)
	}
	for _, file := range created {
		if _, err := os.Lstat(file.Path); !os.IsNotExist(err) {
			t.Fatalf("successful retry left %s: %v", file.Path, err)
		}
	}
}

func TestUndoCreateAcceptsRecordedAfterBlob(t *testing.T) {
	e, _ := newTestEngine(t)
	event := auditEntry(t, audit.NewLogger(e.store), models.EventFileCreate, testUserID, testUsername)
	path := filepath.Join(t.TempDir(), "restored.txt")
	data := []byte("recorded output")
	hash, err := e.blobStore.Store(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.store.CreateUndoEntry(models.UndoEntry{
		ID: models.GenerateID(), AuditLogID: event.ID, Type: models.UndoFileCreate,
		OriginalPath: path, Metadata: map[string]string{"after_blob_hash": hash},
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UndoByAuditLog(Actor{UserID: testUserID}, event.ID, ResolutionCancel); err != nil {
		t.Fatalf("recorded after-content blob should verify created bytes: %v", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("verified create undo left file: %v", err)
	}
}

func TestRecordWrittenFileCreatesRejectsIncompleteEvidence(t *testing.T) {
	e, _ := newTestEngine(t)
	event := auditEntry(t, audit.NewLogger(e.store), models.EventFileCreate, testUserID, testUsername)
	err := e.RecordWrittenFileCreates(event.ID, []filemanager.CreatedFile{
		{Path: "/valid.txt", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("valid")))},
		{Path: "/missing-digest.txt"},
	})
	if err == nil {
		t.Fatal("incomplete content evidence must not produce an undo batch")
	}
	entries, err := e.store.ActiveUndoEntriesForAudit(event.ID)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid batch was partially recorded: %+v, %v", entries, err)
	}
}
