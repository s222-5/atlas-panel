package rootmode

import (
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

func newTestManager(t *testing.T) (*Manager, *db.Store) {
	t.Helper()
	store, err := db.Init(t.TempDir())
	if err != nil {
		t.Fatalf("db.Init: %v", err)
	}
	return NewManager(store, 10*time.Minute), store
}

func TestActivateUsesDefaultDuration(t *testing.T) {
	m, _ := newTestManager(t)

	rs, err := m.Activate("u1", "s1", 0)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if !rs.Active || rs.UserID != "u1" || rs.SessionID != "s1" {
		t.Fatalf("Activate = %+v", rs)
	}
	wantExpiry := rs.StartedAt.Add(10 * time.Minute)
	if !rs.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("ExpiresAt = %v, want %v", rs.ExpiresAt, wantExpiry)
	}

	active, ok := m.IsActive("u1")
	if !ok || active.ID != rs.ID {
		t.Fatalf("IsActive = %+v, %v", active, ok)
	}
}

func TestActivateCustomDuration(t *testing.T) {
	m, _ := newTestManager(t)

	rs, err := m.Activate("u1", "s1", time.Minute)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	wantExpiry := rs.StartedAt.Add(time.Minute)
	if !rs.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("ExpiresAt = %v, want %v", rs.ExpiresAt, wantExpiry)
	}
}

func TestReactivateReplacesExistingSession(t *testing.T) {
	m, _ := newTestManager(t)

	first, err := m.Activate("u1", "s1", time.Minute)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	second, err := m.Activate("u1", "s2", 2*time.Minute)
	if err != nil {
		t.Fatalf("Activate (again): %v", err)
	}
	if second.ID == first.ID {
		t.Fatal("re-activation must create a new session")
	}

	active, ok := m.IsActive("u1")
	if !ok || active.ID != second.ID {
		t.Fatalf("IsActive returned %+v, want session %s", active, second.ID)
	}
}

func TestIsActiveUnknownUser(t *testing.T) {
	m, _ := newTestManager(t)
	if rs, ok := m.IsActive("ghost"); ok || rs != nil {
		t.Fatalf("IsActive(ghost) = %+v, %v; want nil, false", rs, ok)
	}
}

func TestIsActiveExpired(t *testing.T) {
	m, store := newTestManager(t)

	// Store an already-expired but still "active" root session directly.
	if err := store.CreateRootSession(models.RootSession{
		ID: "r1", UserID: "u1", SessionID: "s1",
		StartedAt: time.Now().Add(-time.Hour),
		ExpiresAt: time.Now().Add(-time.Minute),
		Active:    true,
	}); err != nil {
		t.Fatalf("CreateRootSession: %v", err)
	}

	if rs, ok := m.IsActive("u1"); ok || rs != nil {
		t.Fatalf("IsActive(expired) = %+v, %v; want nil, false", rs, ok)
	}
	// IsActive must have deactivated the expired session.
	if _, err := store.GetActiveRootSession("u1"); err != db.ErrNotFound {
		t.Fatalf("expired session still active in store: %v", err)
	}
}

func TestGetRemainingTime(t *testing.T) {
	m, store := newTestManager(t)

	// No session → 0.
	if got := m.GetRemainingTime("u1"); got != 0 {
		t.Fatalf("GetRemainingTime(no session) = %v, want 0", got)
	}

	rs, err := m.Activate("u1", "s1", 0)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	got := m.GetRemainingTime("u1")
	if got <= 9*time.Minute || got > 10*time.Minute+time.Second {
		t.Fatalf("GetRemainingTime = %v, want ~10m", got)
	}
	_ = rs

	// Expired session → 0.
	if err := store.CreateRootSession(models.RootSession{
		ID: "r2", UserID: "u2", SessionID: "s2",
		StartedAt: time.Now().Add(-time.Hour),
		ExpiresAt: time.Now().Add(-time.Minute),
		Active:    true,
	}); err != nil {
		t.Fatalf("CreateRootSession: %v", err)
	}
	if got := m.GetRemainingTime("u2"); got != 0 {
		t.Fatalf("GetRemainingTime(expired) = %v, want 0", got)
	}
}

func TestDeactivate(t *testing.T) {
	m, _ := newTestManager(t)

	if err := m.Deactivate("u1"); err != db.ErrNotFound {
		t.Fatalf("Deactivate(no session) = %v, want ErrNotFound", err)
	}

	if _, err := m.Activate("u1", "s1", 0); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if err := m.Deactivate("u1"); err != nil {
		t.Fatalf("Deactivate: %v", err)
	}
	if rs, ok := m.IsActive("u1"); ok || rs != nil {
		t.Fatalf("IsActive after deactivate = %+v, %v; want nil, false", rs, ok)
	}
	if err := m.Deactivate("u1"); err != db.ErrNotFound {
		t.Fatalf("Deactivate(twice) = %v, want ErrNotFound", err)
	}
}

func TestDeactivateEndsAllGrantsForAccount(t *testing.T) {
	m, store := newTestManager(t)
	now := time.Now()
	for _, session := range []models.RootSession{
		{ID: "expired", UserID: "u1", SessionID: "s1", StartedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute), Active: true},
		{ID: "current", UserID: "u1", SessionID: "s2", StartedAt: now, ExpiresAt: now.Add(time.Minute), Active: true},
	} {
		if err := store.CreateRootSession(session); err != nil {
			t.Fatalf("CreateRootSession: %v", err)
		}
	}
	if _, err := m.Activate("u2", "s3", time.Minute); err != nil {
		t.Fatalf("Activate u2: %v", err)
	}

	if err := m.Deactivate("u1"); err != nil {
		t.Fatalf("Deactivate: %v", err)
	}
	if session, ok := m.IsActive("u1"); ok {
		t.Fatalf("old grant remained active: %+v", session)
	}
	if _, ok := m.IsActive("u2"); !ok {
		t.Fatal("deactivating u1 also ended u2's grant")
	}
}

func TestCleanupExpired(t *testing.T) {
	m, store := newTestManager(t)

	if err := store.CreateRootSession(models.RootSession{
		ID: "r1", UserID: "u1", SessionID: "s1",
		StartedAt: time.Now().Add(-time.Hour),
		ExpiresAt: time.Now().Add(-time.Minute),
		Active:    true,
	}); err != nil {
		t.Fatalf("CreateRootSession: %v", err)
	}
	active, err := m.Activate("u2", "s2", time.Minute)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}

	if err := m.CleanupExpired(); err != nil {
		t.Fatalf("CleanupExpired: %v", err)
	}
	if _, err := store.GetActiveRootSession("u1"); err != db.ErrNotFound {
		t.Fatalf("expired session survived cleanup: %v", err)
	}
	if rs, ok := m.IsActive("u2"); !ok || rs.ID != active.ID {
		t.Fatalf("active session lost by cleanup: %+v, %v", rs, ok)
	}
}
