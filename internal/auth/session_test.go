package auth

import (
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
)

func newSessionEnv(t *testing.T, lifetime, idle time.Duration) (*SessionManager, *db.Store) {
	t.Helper()
	store, err := db.Init(t.TempDir())
	if err != nil {
		t.Fatalf("db.Init: %v", err)
	}
	return NewSessionManager(store, lifetime, idle), store
}

func TestCreateAndValidateSession(t *testing.T) {
	sm, _ := newSessionEnv(t, time.Hour, 30*time.Minute)

	sess, err := sm.CreateSession("u1", "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if len(sess.Token) != 64 {
		t.Fatalf("token length = %d, want 64", len(sess.Token))
	}
	if got := sess.ExpiresAt.Sub(sess.CreatedAt); got != time.Hour {
		t.Fatalf("session lifetime = %v, want 1h", got)
	}
	if sess.UserID != "u1" || sess.IPAddress != "127.0.0.1" {
		t.Fatalf("session = %+v", sess)
	}

	got, err := sm.ValidateSession(sess.Token)
	if err != nil {
		t.Fatalf("ValidateSession: %v", err)
	}
	if got.ID != sess.ID {
		t.Fatalf("ValidateSession.ID = %q, want %q", got.ID, sess.ID)
	}
	if got.LastActivityAt.Before(sess.LastActivityAt) {
		t.Fatal("LastActivityAt not bumped on validation")
	}
}

func TestValidateUnknownToken(t *testing.T) {
	sm, _ := newSessionEnv(t, time.Hour, 30*time.Minute)
	if _, err := sm.ValidateSession("nope"); err != db.ErrNotFound {
		t.Fatalf("ValidateSession(unknown) = %v, want ErrNotFound", err)
	}
}

func TestValidateExpiredSessionDeletesIt(t *testing.T) {
	sm, store := newSessionEnv(t, time.Hour, 30*time.Minute)

	sess, err := sm.CreateSession("u1", "127.0.0.1", "agent")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// Force the session past its absolute expiry.
	sess.ExpiresAt = time.Now().Add(-time.Minute)
	if err := store.UpdateSession(*sess); err != nil {
		t.Fatalf("UpdateSession: %v", err)
	}

	if _, err := sm.ValidateSession(sess.Token); err != db.ErrNotFound {
		t.Fatalf("ValidateSession(expired) = %v, want ErrNotFound", err)
	}
	if _, err := store.GetSession(sess.Token); err != db.ErrNotFound {
		t.Fatal("expired session not deleted")
	}
}

func TestValidateIdleSessionDeletesIt(t *testing.T) {
	sm, store := newSessionEnv(t, 2*time.Hour, 10*time.Minute)

	sess, err := sm.CreateSession("u1", "127.0.0.1", "agent")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// Still within absolute expiry, but idle beyond the inactivity timeout.
	sess.LastActivityAt = time.Now().Add(-11 * time.Minute)
	if err := store.UpdateSession(*sess); err != nil {
		t.Fatalf("UpdateSession: %v", err)
	}

	if _, err := sm.ValidateSession(sess.Token); err != db.ErrNotFound {
		t.Fatalf("ValidateSession(idle) = %v, want ErrNotFound", err)
	}
	if _, err := store.GetSession(sess.Token); err != db.ErrNotFound {
		t.Fatal("idle session not deleted")
	}
}

func TestDestroySession(t *testing.T) {
	sm, _ := newSessionEnv(t, time.Hour, 30*time.Minute)

	sess, err := sm.CreateSession("u1", "127.0.0.1", "agent")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := sm.DestroySession(sess.Token); err != nil {
		t.Fatalf("DestroySession: %v", err)
	}
	if err := sm.DestroySession(sess.Token); err != db.ErrNotFound {
		t.Fatalf("DestroySession(twice) = %v, want ErrNotFound", err)
	}
}

func TestCleanupExpiredSessions(t *testing.T) {
	sm, store := newSessionEnv(t, time.Hour, 30*time.Minute)

	keep, err := sm.CreateSession("u1", "127.0.0.1", "agent")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	drop, err := sm.CreateSession("u1", "127.0.0.1", "agent")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	drop.ExpiresAt = time.Now().Add(-time.Minute)
	if err := store.UpdateSession(*drop); err != nil {
		t.Fatalf("UpdateSession: %v", err)
	}

	n, err := sm.CleanupExpiredSessions()
	if err != nil || n != 1 {
		t.Fatalf("CleanupExpiredSessions = %d, %v; want 1, nil", n, err)
	}
	if _, err := store.GetSession(keep.Token); err != nil {
		t.Fatal("active session removed by cleanup")
	}
	if _, err := store.GetSession(drop.Token); err != db.ErrNotFound {
		t.Fatal("expired session survived cleanup")
	}
}

func TestGenerateCSRFToken(t *testing.T) {
	sm, _ := newSessionEnv(t, time.Hour, 30*time.Minute)
	a, b := sm.GenerateCSRFToken(), sm.GenerateCSRFToken()
	if len(a) != 64 {
		t.Fatalf("CSRF token length = %d, want 64", len(a))
	}
	if a == b {
		t.Fatal("two CSRF tokens are identical")
	}
}
