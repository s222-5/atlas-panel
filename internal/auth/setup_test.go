package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

func newSetupEnv(t *testing.T) (*SetupManager, *db.Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := db.Init(dir) // creates <dir>/db for setup.json
	if err != nil {
		t.Fatalf("db.Init: %v", err)
	}
	return NewSetupManager(store, dir), store
}

func TestSetupTokenOneTimeFlow(t *testing.T) {
	sm, _ := newSetupEnv(t)

	token, err := sm.GenerateSetupToken()
	if err != nil {
		t.Fatalf("GenerateSetupToken: %v", err)
	}
	words := strings.Split(token, "-")
	if len(words) != 6 {
		t.Fatalf("token has %d words, want 6", len(words))
	}

	// A wrong token does not burn the real one.
	if sm.ValidateSetupToken("wrong-wrong-wrong-wrong-wrong-wrong") {
		t.Fatal("wrong token accepted")
	}

	if !sm.ValidateSetupToken(token) {
		t.Fatal("valid token rejected")
	}
	// One-time use: the same token must fail afterwards.
	if sm.ValidateSetupToken(token) {
		t.Fatal("reused setup token accepted")
	}
}

func TestValidateSetupTokenMissingFile(t *testing.T) {
	sm, _ := newSetupEnv(t)
	if sm.ValidateSetupToken("anything") {
		t.Fatal("token accepted without setup file")
	}
}

func TestIsSetupCompleteAndCreateSuperuser(t *testing.T) {
	sm, _ := newSetupEnv(t)

	if sm.IsSetupComplete() {
		t.Fatal("setup reported complete with no users")
	}

	u, err := sm.CreateSuperuser("admin", "s3cret-pass")
	if err != nil {
		t.Fatalf("CreateSuperuser: %v", err)
	}
	if u.Role != models.RoleSuperuser {
		t.Fatalf("role = %q, want superuser", u.Role)
	}
	if u.PasswordHash == "" || !IsArgon2id(u.PasswordHash) {
		t.Fatalf("password hash %q is not an argon2id PHC string", u.PasswordHash)
	}
	if len(u.RecoveryCodes) != 10 {
		t.Fatalf("recovery codes = %d, want 10", len(u.RecoveryCodes))
	}
	if !VerifyPassword("s3cret-pass", u.PasswordHash, u.Salt) {
		t.Fatal("stored hash does not verify the password")
	}

	if !sm.IsSetupComplete() {
		t.Fatal("setup not complete after creating superuser")
	}

	// Duplicate username (case-insensitive) is rejected by the store.
	if _, err := sm.CreateSuperuser("ADMIN", "another-pass"); err != db.ErrAlreadyExists {
		t.Fatalf("duplicate superuser = %v, want ErrAlreadyExists", err)
	}
}

func TestSetupTokenConcurrentConsumption(t *testing.T) {
	sm, _ := newSetupEnv(t)
	token, err := sm.GenerateSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan bool, 32)
	for range cap(results) {
		go func() { results <- sm.ValidateSetupToken(token) }()
	}
	wins := 0
	for range cap(results) {
		if <-results {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("accepted %d times", wins)
	}
}

func TestSetupDeliveryLifecycle(t *testing.T) {
	sm, _ := newSetupEnv(t)
	defer sm.Close()
	path := filepath.Join(sm.dataDir, "setup.token")
	read := func() string {
		if err := sm.PrepareSetup(sm.dataDir); err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("unsafe setup delivery")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	absent := func() {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("delivery not removed")
		}
	}
	old := read()
	next := read()
	if sm.ValidateSetupToken(old) {
		t.Fatal("old token accepted")
	}
	sm.mu.Lock()
	sm.deadline = time.Now()
	sm.mu.Unlock()
	if sm.ValidateSetupToken(next) {
		t.Fatal("expired token accepted")
	}
	absent()
	if !sm.ValidateSetupToken(read()) {
		t.Fatal("fresh token rejected")
	}
	absent()
	if _, err := sm.CreateSuperuser("admin", "test-only-password"); err != nil {
		t.Fatal(err)
	}
	if err := sm.PrepareSetup(sm.dataDir); err != nil {
		t.Fatal(err)
	}
	absent()
}

func TestRuntimeSetupPermissions(t *testing.T) {
	sm, _ := newSetupEnv(t)
	defer sm.Close()
	dir := t.TempDir()
	if err := sm.PrepareSetup(dir); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "setup.token"))
	if err != nil || st.Mode().Perm() != 0 {
		t.Fatal("unprivileged read allowed")
	}
}

func TestSetupAutomaticExpiry(t *testing.T) {
	sm, _ := newSetupEnv(t)
	path := filepath.Join(sm.dataDir, "setup.token")
	synctest.Test(t, func(t *testing.T) {
		defer sm.Close()
		if err := sm.PrepareSetup(sm.dataDir); err != nil {
			t.Fatal(err)
		}
		token, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(15*time.Minute - time.Second)
		if _, err := os.Stat(path); err != nil {
			t.Fatal("delivery expired early")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("expiry left delivery behind")
		}
		if sm.ValidateSetupToken(strings.TrimSpace(string(token))) {
			t.Fatal("expired token accepted")
		}
	})
}
