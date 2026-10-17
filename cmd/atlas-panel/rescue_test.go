package main

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// seedSuperuser creates a superuser with TOTP, one session and an active
// root session inside dataDir.
func seedSuperuser(t *testing.T, dataDir string) {
	t.Helper()
	store, err := db.Init(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	hash, salt, err := auth.HashPassword("old-password")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := store.CreateUser(models.User{
		ID: "su-1", Username: "root", PasswordHash: hash, Salt: salt,
		TOTPSecret: "SUPERSECRETTOTP", TOTPEnabled: true,
		RecoveryCodes: []string{"OLD1CODE"},
		Role:          models.RoleSuperuser,
		CreatedAt:     now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSession(models.Session{
		ID: "s1", UserID: "su-1", Token: "tok1",
		CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastActivityAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRootSession(models.RootSession{
		ID: "r1", UserID: "su-1", SessionID: "s1",
		StartedAt: now, ExpiresAt: now.Add(10 * time.Minute), Active: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRunRescueYes(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("ATLAS_DATA_DIR", dataDir)
	t.Chdir(t.TempDir())
	seedSuperuser(t, dataDir)

	var out bytes.Buffer
	if err := runRescue([]string{"--yes"}, &out); err != nil {
		t.Fatalf("runRescue: %v", err)
	}
	text := out.String()

	// The one-time password must be printed.
	m := regexp.MustCompile(`Temporary password: (\S+)`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("output missing temporary password:\n%s", text)
	}

	// Fresh store view of the same data directory.
	fresh, err := db.Init(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	u, err := fresh.GetUserByID("su-1")
	if err != nil {
		t.Fatal(err)
	}
	if !auth.VerifyPassword(m[1], u.PasswordHash, u.Salt) {
		t.Fatal("printed password does not verify against the new hash")
	}
	if u.TOTPEnabled || u.TOTPSecret != "" {
		t.Fatal("TOTP was not disabled")
	}
	if len(u.RecoveryCodes) != 10 || u.RecoveryCodes[0] == "OLD1CODE" {
		t.Fatalf("recovery codes = %v, want 10 fresh codes", u.RecoveryCodes)
	}
	if _, err := fresh.GetSession("tok1"); err != db.ErrNotFound {
		t.Fatalf("session should be revoked, got %v", err)
	}
	if _, err := fresh.GetActiveRootSession("su-1"); err != db.ErrNotFound {
		t.Fatalf("root session should be terminated, got %v", err)
	}

	// The reset is recorded in the audit chain.
	last, err := fresh.GetLastAuditLog()
	if err != nil {
		t.Fatal(err)
	}
	if last.EventCode != models.EventRecoveryReset || last.Params["via"] != "cli" {
		t.Fatalf("audit entry = %+v, want RECOVERY_RESET via=cli", last)
	}
}

func TestRunRescueNoSuperuser(t *testing.T) {
	t.Setenv("ATLAS_DATA_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	err := runRescue([]string{"--yes"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "no superuser") {
		t.Fatalf("err = %v, want 'no superuser'", err)
	}
}

func TestRunRescueRequiresConfirmation(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("ATLAS_DATA_DIR", dataDir)
	t.Chdir(t.TempDir())
	seedSuperuser(t, dataDir)

	// Without --yes the non-interactive run must refuse (no TTY / no RESET).
	if err := runRescue(nil, io.Discard); err == nil {
		t.Fatal("expected confirmation refusal without --yes")
	}

	// Nothing changed: the old session still exists.
	fresh, err := db.Init(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.GetSession("tok1"); err != nil {
		t.Fatalf("session must survive a refused rescue, got %v", err)
	}
}

func TestRunRescueRefusesWhilePanelRunning(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("ATLAS_DATA_DIR", dataDir)
	t.Chdir(t.TempDir())
	seedSuperuser(t, dataDir)

	// Simulate a live panel holding the data-directory lock.
	lock, err := db.AcquireDataDirLock(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()

	err = runRescue([]string{"--yes"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "panel is running") {
		t.Fatalf("err = %v, want refusal mentioning running panel", err)
	}

	// The store must be untouched: the old session is still valid.
	fresh, err := db.Init(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.GetSession("tok1"); err != nil {
		t.Fatalf("session must survive a refused rescue, got %v", err)
	}
}
