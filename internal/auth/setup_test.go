package auth

import (
	"strings"
	"testing"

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
		t.Fatalf("token %q has %d words, want 6", token, len(words))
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
