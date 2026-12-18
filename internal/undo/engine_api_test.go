package undo

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
)

const (
	testUserID   = "u-1"
	testUsername = "alice"
)

// auditEntry appends a test audit record and returns it.
func auditEntry(t *testing.T, log *audit.Logger, ev models.EventCode, userID, username string) *models.AuditLog {
	t.Helper()
	al, err := log.Log(audit.LogEntry{
		UserID: userID, Username: username,
		EventCode: ev, Target: "test", Status: "success",
	})
	if err != nil {
		t.Fatalf("audit log: %v", err)
	}
	return al
}

// ---------------------------------------------------------------------------
// Preview & permission matrix
// ---------------------------------------------------------------------------

func TestPreviewPermission(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)

	own := auditEntry(t, log, models.EventServiceStop, testUserID, testUsername)
	if _, err := e.RecordServiceToggle(own.ID, "nginx.service", "stop", models.ServiceUnit{Name: "nginx.service", Active: true}); err != nil {
		t.Fatal(err)
	}
	other := auditEntry(t, log, models.EventServiceStart, "u-other", "other")
	if _, err := e.RecordServiceToggle(other.ID, "sshd.service", "start", models.ServiceUnit{Name: "sshd.service", Active: false}); err != nil {
		t.Fatal(err)
	}

	ownActor := Actor{UserID: testUserID, Username: testUsername}
	superActor := Actor{UserID: "u-super", Username: "super", IsSuperuser: true}
	foreignActor := Actor{UserID: "u-other", Username: "other"}

	if _, err := e.PreviewByAuditLog(ownActor, own.ID); err != nil {
		t.Fatalf("own op preview: %v", err)
	}
	if _, err := e.PreviewByAuditLog(superActor, own.ID); err != nil {
		t.Fatalf("superuser preview: %v", err)
	}
	if _, err := e.PreviewByAuditLog(foreignActor, own.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign preview = %v, want ErrForbidden", err)
	}
	if _, err := e.PreviewByAuditLog(ownActor, "no-such-audit"); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("missing audit = %v, want db.ErrNotFound", err)
	}
}

func TestPreviewFieldsAndConflict(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	path := filepath.Join(t.TempDir(), "conflict.txt")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	al := auditEntry(t, log, models.EventFileModify, "u1", "alice")
	if err := e.RecordFileModify(al.ID, path, []byte("original"), 0o644, 0, 0); err != nil {
		t.Fatal(err)
	}

	// No conflict while the file matches expectations.
	actor := Actor{UserID: "u1", Username: "alice"}
	item, err := e.PreviewByAuditLog(actor, al.ID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Conflict != nil {
		t.Fatalf("unexpected conflict: %+v", item.Conflict)
	}
	if item.RootRequired {
		t.Fatal("file op must not require root")
	}
	if item.Redoable {
		t.Fatal("file_modify must not be redoable")
	}

	// External modification → conflict shows up in the preview.
	if err := os.WriteFile(path, []byte("changed by someone else"), 0o644); err != nil {
		t.Fatal(err)
	}
	item, err = e.PreviewByAuditLog(actor, al.ID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Conflict == nil || item.Conflict.Type != ConflictModifiedSince {
		t.Fatalf("conflict = %+v, want modified_since", item.Conflict)
	}
}

func TestPreviewServiceToggleRootFlag(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	al := auditEntry(t, log, models.EventServiceStop, testUserID, testUsername)
	if _, err := e.RecordServiceToggle(al.ID, "nginx.service", "stop", models.ServiceUnit{Name: "nginx.service", Active: true}); err != nil {
		t.Fatal(err)
	}
	item, err := e.PreviewByAuditLog(Actor{UserID: testUserID}, al.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !item.RootRequired {
		t.Fatal("service_toggle must require root")
	}
	if !item.Redoable {
		t.Fatal("service_toggle must be redoable")
	}
}

func TestPreviewSinceSkipsForeign(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	own := auditEntry(t, log, models.EventServiceStop, testUserID, testUsername)
	if _, err := e.RecordServiceToggle(own.ID, "nginx.service", "stop", models.ServiceUnit{Name: "nginx.service"}); err != nil {
		t.Fatal(err)
	}
	foreign := auditEntry(t, log, models.EventServiceStop, "u-other", "other")
	if _, err := e.RecordServiceToggle(foreign.ID, "sshd.service", "stop", models.ServiceUnit{Name: "sshd.service"}); err != nil {
		t.Fatal(err)
	}

	items, err := e.PreviewSince(Actor{UserID: testUserID}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].AuditLog.ID != own.ID {
		t.Fatalf("PreviewSince = %d items, want only own entry", len(items))
	}

	all, err := e.PreviewSince(Actor{UserID: "u-super", IsSuperuser: true}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("superuser PreviewSince = %d items, want 2", len(all))
	}
}

// ---------------------------------------------------------------------------
// UndoByAuditLog: strategy, cascade, permissions
// ---------------------------------------------------------------------------

func TestUndoByAuditLogConflictStrategies(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	path := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	al := auditEntry(t, log, models.EventFileModify, "u1", "alice")
	if err := e.RecordFileModify(al.ID, path, []byte("original"), 0o644, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}

	actor := Actor{UserID: "u1", Username: "alice"}

	// cancel (default): refuse with a ConflictError.
	_, err := e.UndoByAuditLog(actor, al.ID, ResolutionCancel)
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.Conflict.Type != ConflictModifiedSince {
		t.Fatalf("cancel strategy err = %v, want ConflictError", err)
	}

	// force: proceed anyway, restoring the original content.
	ids, err := e.UndoByAuditLog(actor, al.ID, ResolutionForce)
	if err != nil || len(ids) != 1 {
		t.Fatalf("force strategy: ids=%v err=%v", ids, err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "original" {
		t.Fatalf("restored content = %q", data)
	}

	// Second undo is rejected.
	if _, err := e.UndoByAuditLog(actor, al.ID, ResolutionForce); !errors.Is(err, ErrAlreadyUndone) {
		t.Fatalf("second undo = %v, want ErrAlreadyUndone", err)
	}

	// Foreign actor is rejected even before the already-undone check.
	if _, err := e.UndoByAuditLog(Actor{UserID: "u-x"}, al.ID, ResolutionForce); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign undo = %v, want ErrForbidden", err)
	}
}

func TestUndoByAuditLogCascadeOrder(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	dir := t.TempDir()
	path := filepath.Join(dir, "cascade.txt")

	// audit1 creates the file; audit2 modifies it. Cascading the create-undo
	// must first restore the modify (from its backup blob), then delete.
	al1 := auditEntry(t, log, models.EventFileCreate, testUserID, testUsername)
	if err := e.RecordWrittenFileCreate(al1.ID, path, fmt.Sprintf("%x", sha256.Sum256([]byte("v1")))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	al2 := auditEntry(t, log, models.EventFileModify, testUserID, testUsername)
	if err := e.RecordFileModify(al2.ID, path, []byte("v1"), 0o644, 0, 0); err != nil {
		t.Fatal(err)
	}

	// Two additional writes must be undone newest first. Each conflict
	// check must see the content restored by the previous undo step.
	for _, pair := range [][2]string{{"v1", "v2"}, {"v2", "v3"}} {
		event := auditEntry(t, log, models.EventFileModify, testUserID, testUsername)
		if err := os.WriteFile(path, []byte(pair[1]), 0644); err != nil {
			t.Fatal(err)
		}
		if err := e.RecordFileModifyAfter(event.ID, path, []byte(pair[0]), 0644, 0, 0, fmt.Sprintf("%x", sha256.Sum256([]byte(pair[1])))); err != nil {
			t.Fatal(err)
		}
	}
	actor := Actor{UserID: testUserID, Username: testUsername}
	ids, err := e.UndoByAuditLog(actor, al1.ID, ResolutionCascade)
	if err != nil {
		t.Fatalf("cascade: %v", err)
	}
	if len(ids) != 4 {
		t.Fatalf("cascade undone %d entries, want 4", len(ids))
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cascade should end with the file removed, stat err=%v", err)
	}
	entry2, err := e.store.GetUndoEntryByAuditLog(al2.ID)
	if err != nil || !entry2.Undone {
		t.Fatalf("modify entry after cascade: %+v err=%v", entry2, err)
	}
}

func TestUndoByAuditLogPermission(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	al := auditEntry(t, log, models.EventServiceStop, testUserID, testUsername)
	if _, err := e.RecordServiceToggle(al.ID, "nginx.service", "stop", models.ServiceUnit{Name: "nginx.service"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UndoByAuditLog(Actor{UserID: "u-other"}, al.ID, ResolutionCancel); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign undo = %v, want ErrForbidden", err)
	}
}

// ---------------------------------------------------------------------------
// Redo
// ---------------------------------------------------------------------------

// mustUndoID looks up the undo entry ID linked to an audit log.
func mustUndoID(t *testing.T, e *Engine, auditLogID string) string {
	t.Helper()
	entry, err := e.store.GetUndoEntryByAuditLog(auditLogID)
	if err != nil {
		t.Fatalf("GetUndoEntryByAuditLog(%s): %v", auditLogID, err)
	}
	return entry.ID
}

func TestRedoServiceToggleRoundtrip(t *testing.T) {
	e, _ := newTestEngine(t)
	var calls []string
	e.SetServiceReverser(func(_ context.Context, unit, action string) error {
		calls = append(calls, unit+" "+action)
		return nil
	})
	log := audit.NewLogger(e.store)
	al := auditEntry(t, log, models.EventServiceStop, testUserID, testUsername)
	if _, err := e.RecordServiceToggle(al.ID, "nginx.service", "stop", models.ServiceUnit{Name: "nginx.service", Active: true}); err != nil {
		t.Fatal(err)
	}

	actor := Actor{UserID: testUserID, Username: testUsername}

	// Redo before undo is rejected.
	if _, err := e.Redo(context.Background(), actor, al.ID); !errors.Is(err, ErrNotUndone) {
		t.Fatalf("redo live entry = %v, want ErrNotUndone", err)
	}

	if _, err := e.UndoByAuditLog(actor, al.ID, ResolutionCancel); err != nil {
		t.Fatalf("undo: %v", err)
	}
	id, err := e.Redo(context.Background(), actor, al.ID)
	if err != nil {
		t.Fatalf("redo: %v", err)
	}
	entry, err := e.store.GetUndoEntry(id)
	if err != nil || entry.Undone {
		t.Fatalf("entry after redo = %+v err=%v, want Undone=false", entry, err)
	}
	// Undo applied the inverse (start); redo re-applies the original (stop).
	if len(calls) != 2 || calls[0] != "nginx.service start" || calls[1] != "nginx.service stop" {
		t.Fatalf("reverser calls = %v", calls)
	}

	// Redo again → not undone.
	if _, err := e.Redo(context.Background(), actor, al.ID); !errors.Is(err, ErrNotUndone) {
		t.Fatalf("second redo = %v, want ErrNotUndone", err)
	}
	// Foreign actor forbidden.
	if _, err := e.Redo(context.Background(), Actor{UserID: "u-other"}, al.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign redo = %v, want ErrForbidden", err)
	}
}

func TestRedoFileCreateDeleteRename(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	dir := t.TempDir()
	actor := Actor{UserID: "u1", Username: "alice"}

	// file_create with an after-content blob.
	createPath := filepath.Join(dir, "new.txt")
	afterHash, err := e.blobStore.Store([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	alCreate := auditEntry(t, log, models.EventFileCreate, "u1", "alice")
	if err := e.store.CreateUndoEntry(models.UndoEntry{
		ID:           models.GenerateID(),
		AuditLogID:   alCreate.ID,
		Type:         models.UndoFileCreate,
		OriginalPath: createPath,
		OriginalMode: 0o644,
		Metadata:     map[string]string{"after_blob_hash": afterHash},
		CreatedAt:    time.Now(),
		ExpiresAt:    time.Now().Add(time.Hour),
		Undone:       true, // as if it had been undone already
	}); err != nil {
		t.Fatal(err)
	}
	if id, err := e.Redo(context.Background(), actor, alCreate.ID); err != nil || id == "" {
		t.Fatalf("redo file_create: %v", err)
	}
	if data, _ := os.ReadFile(createPath); string(data) != "hello" {
		t.Fatalf("recreated content = %q", data)
	}

	// file_delete: undo restores, redo removes again.
	deletePath := filepath.Join(dir, "doomed.txt")
	if err := os.WriteFile(deletePath, []byte("bye"), 0o644); err != nil {
		t.Fatal(err)
	}
	alDelete := auditEntry(t, log, models.EventFileDelete, "u1", "alice")
	if err := e.RecordFileDelete(alDelete.ID, deletePath, []byte("bye"), 0o644, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(deletePath); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UndoByAuditLog(actor, alDelete.ID, ResolutionCancel); err != nil {
		t.Fatalf("undo delete: %v", err)
	}
	if _, err := os.Stat(deletePath); err != nil {
		t.Fatalf("undo should restore: %v", err)
	}
	if err := os.WriteFile(deletePath, []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	var conflict *ConflictError
	if _, err := e.Redo(context.Background(), actor, alDelete.ID); !errors.As(err, &conflict) {
		t.Fatalf("expected redo conflict: %v", err)
	}
	if data, err := os.ReadFile(deletePath); err != nil || string(data) != "edited" {
		t.Fatalf("changed file lost: %q, %v", data, err)
	}
	if err := os.WriteFile(deletePath, []byte("bye"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Redo(context.Background(), actor, alDelete.ID); err != nil {
		t.Fatalf("redo delete: %v", err)
	}
	if _, err := os.Stat(deletePath); !os.IsNotExist(err) {
		t.Fatalf("redo should remove the file again, stat err=%v", err)
	}

	// file_rename: undo renames back, redo renames forward.
	oldPath := filepath.Join(dir, "old.txt")
	newPath := filepath.Join(dir, "renamed.txt")
	if err := os.WriteFile(oldPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	alRename := auditEntry(t, log, models.EventFileRename, "u1", "alice")
	if err := e.RecordFileRename(alRename.ID, oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UndoByAuditLog(actor, alRename.ID, ResolutionCancel); err != nil {
		t.Fatalf("undo rename: %v", err)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("undo rename should restore old path: %v", err)
	}
	if _, err := e.Redo(context.Background(), actor, alRename.ID); err != nil {
		t.Fatalf("redo rename: %v", err)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("redo rename should move to new path: %v", err)
	}
}

func TestRedoUnsupported(t *testing.T) {
	e, _ := newTestEngine(t)
	log := audit.NewLogger(e.store)
	actor := Actor{UserID: "u1"}
	path := filepath.Join(t.TempDir(), "mode.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// chmod is undo-only.
	alChmod := auditEntry(t, log, models.EventFileChmod, "u1", "alice")
	if err := e.RecordChmod(alChmod.ID, path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.store.MarkUndone(mustUndoID(t, e, alChmod.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Redo(context.Background(), actor, alChmod.ID); !errors.Is(err, ErrRedoUnsupported) {
		t.Fatalf("redo chmod = %v, want ErrRedoUnsupported", err)
	}

	// file_create without an after blob is not redoable.
	alCreate := auditEntry(t, log, models.EventFileCreate, "u1", "alice")
	if err := e.RecordFileCreate(alCreate.ID, filepath.Join(t.TempDir(), "bare.txt")); err != nil {
		t.Fatal(err)
	}
	if err := e.store.MarkUndone(mustUndoID(t, e, alCreate.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Redo(context.Background(), actor, alCreate.ID); !errors.Is(err, ErrRedoUnsupported) {
		t.Fatalf("redo create without blob = %v, want ErrRedoUnsupported", err)
	}
}

func TestUndoBatchCreate(t *testing.T) {
	e, _ := newTestEngine(t)
	event := auditEntry(t, audit.NewLogger(e.store), models.EventFileCreate, testUserID, testUsername)
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "one"), filepath.Join(dir, "two")}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("file"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var created []filemanager.CreatedFile
	for _, path := range paths {
		created = append(created, filemanager.CreatedFile{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("file")))})
	}
	if err := e.RecordWrittenFileCreates(event.ID, created); err != nil {
		t.Fatal(err)
	}
	done, err := e.UndoByAuditLog(Actor{UserID: testUserID}, event.ID, ResolutionCancel)
	if err != nil || len(done) != 2 {
		t.Fatalf("batch undo: %v, %v", done, err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("file still present: %s", p)
		}
	}
}
