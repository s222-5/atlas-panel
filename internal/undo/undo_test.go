package undo

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// newTestEngine builds an engine over a temporary store.
func newTestEngine(t *testing.T) (*Engine, *db.Store) {
	t.Helper()
	store, err := db.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bs, err := NewBlobStore(filepath.Join(t.TempDir(), "undo"))
	if err != nil {
		t.Fatal(err)
	}
	return NewEngine(store, bs), store
}

func TestRecordServiceToggleAndUndo(t *testing.T) {
	e, store := newTestEngine(t)

	before := models.ServiceUnit{
		Name: "nginx.service", Active: false, Enabled: false,
		UnitFileState: "disabled",
	}
	entryID, err := e.RecordServiceToggle("audit-1", "nginx.service", "start", before)
	if err != nil {
		t.Fatal(err)
	}

	entries, _, err := store.ListUndoEntries(1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	entry := entries[0]
	if entry.ID != entryID {
		t.Errorf("returned id %q != stored id %q", entryID, entry.ID)
	}
	if entry.Type != models.UndoServiceToggle {
		t.Errorf("type = %s, want service_toggle", entry.Type)
	}
	if entry.AuditLogID != "audit-1" {
		t.Errorf("audit log id = %q", entry.AuditLogID)
	}
	if entry.Metadata["unit"] != "nginx.service" ||
		entry.Metadata["action"] != "start" ||
		entry.Metadata["inverse_action"] != "stop" ||
		entry.Metadata["prev_active"] != "false" ||
		entry.Metadata["prev_unit_file_state"] != "disabled" {
		t.Errorf("metadata = %v", entry.Metadata)
	}

	// Undo without a configured reverser fails.
	if err := e.Undo(entry.ID); err == nil ||
		!strings.Contains(err.Error(), "reverser not configured") {
		t.Fatalf("undo without reverser: %v", err)
	}

	// With a reverser, undo applies the inverse action.
	var gotUnit, gotAction string
	e.SetServiceReverser(func(_ context.Context, unit, action string) error {
		gotUnit, gotAction = unit, action
		return nil
	})
	if err := e.Undo(entry.ID); err != nil {
		t.Fatal(err)
	}
	if gotUnit != "nginx.service" || gotAction != "stop" {
		t.Fatalf("reverser called with %q/%q, want nginx.service/stop", gotUnit, gotAction)
	}

	// Second undo is refused.
	if err := e.Undo(entry.ID); err == nil ||
		!strings.Contains(err.Error(), "already undone") {
		t.Fatalf("second undo: %v", err)
	}

	stored, err := store.GetUndoEntry(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !stored.Undone {
		t.Error("entry must be marked undone")
	}
}

func TestRecordServiceToggleRejectsRestart(t *testing.T) {
	e, store := newTestEngine(t)
	if _, err := e.RecordServiceToggle("a", "nginx.service", "restart",
		models.ServiceUnit{Name: "nginx.service"}); err == nil {
		t.Fatal("restart must be rejected as irreversible (design doc §10)")
	}
	if entries, _, _ := store.ListUndoEntries(1, 10); len(entries) != 0 {
		t.Errorf("no entry should be recorded, got %d", len(entries))
	}
}

func TestUndoServiceToggleReverserErrorKeepsEntry(t *testing.T) {
	e, store := newTestEngine(t)
	if _, err := e.RecordServiceToggle("a", "nginx.service", "enable",
		models.ServiceUnit{Name: "nginx.service", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	entries, _, _ := store.ListUndoEntries(1, 10)
	entry := entries[0]

	e.SetServiceReverser(func(context.Context, string, string) error {
		return errors.New("helper down")
	})
	if err := e.Undo(entry.ID); err == nil ||
		!strings.Contains(err.Error(), "helper down") {
		t.Fatalf("err = %v, want wrapped helper error", err)
	}

	// Failed undo must NOT mark the entry undone — it stays retryable.
	stored, err := store.GetUndoEntry(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Undone {
		t.Error("failed undo must not mark entry undone")
	}
}
