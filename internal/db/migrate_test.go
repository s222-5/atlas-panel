package db

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

// writeLegacyJSON marshals v into <dir>/db/<name> (the old store's layout).
func writeLegacyJSON(t *testing.T, dir, name string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "db", name), data, 0600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// legacyChain builds n GENESIS-chained audit entries using the same rule as
// internal/audit (names varied to exercise the filter path).
func legacyChain(base time.Time, n int) []models.AuditLog {
	out := make([]models.AuditLog, 0, n)
	prev := genesisPrevHash
	for i := 1; i <= n; i++ {
		e := models.AuditLog{
			ID:        "audit-" + string(rune('0'+i)),
			Seq:       int64(i),
			PrevHash:  prev,
			Timestamp: base.Add(time.Duration(i) * time.Minute),
			UserID:    "u-1",
			Username:  "admin",
			RootMode:  i == 2,
			EventCode: models.EventUserLogin,
			Params:    map[string]string{"n": "1"},
			Target:    "svc nginx",
			Status:    "success",
			IPAddress: "127.0.0.1",
		}
		e.Hash = computeAuditHash(e.PrevHash, e.Seq, e.Timestamp,
			e.UserID, e.Username, e.RootMode, e.EventCode, e.Params,
			e.Target, e.Status, e.IPAddress)
		prev = e.Hash
		out = append(out, e)
	}
	return out
}

func readJSONRaw(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "db", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

func globBak(t *testing.T, dir, name string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, "db", name+".bak.*"))
	if err != nil || len(m) == 0 {
		t.Fatalf("expected .bak.* for %s, got %v, %v", name, m, err)
	}
	return m
}

func storeSchemaVersion(t *testing.T, s *Store) int64 {
	t.Helper()
	var v int64
	if err := s.db.QueryRow(`SELECT version FROM schema_version LIMIT 1`).Scan(&v); err != nil {
		t.Fatalf("schema_version: %v", err)
	}
	return v
}

func TestMigrationCopiesEverything(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "db"), 0700); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	user := models.User{ID: "u-1", Username: "admin", PasswordHash: "ph", Salt: "s",
		TOTPSecret: "TOTP", TOTPEnabled: true, RecoveryCodes: []string{"AA", "BB"},
		Role: models.RoleSuperuser, LinuxUser: "sysop",
		CreatedAt: now, UpdatedAt: now}
	sess := models.Session{ID: "s-1", UserID: "u-1", Token: "tok", IPAddress: "10.0.0.1",
		UserAgent: "ua", CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastActivityAt: now}
	rs := models.RootSession{ID: "r-1", UserID: "u-1", SessionID: "s-1",
		StartedAt: now, ExpiresAt: now.Add(10 * time.Minute), Active: true}
	undoEntry := models.UndoEntry{ID: "undo-1", AuditLogID: "audit-3", Type: models.UndoServiceToggle,
		Metadata: map[string]string{"unit": "nginx"}, CreatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour)}
	snip := models.Snippet{ID: "sn-1", UserID: "u-1", Title: "t", Command: "ls", CreatedAt: now}
	chain := legacyChain(now, 3)

	writeLegacyJSON(t, dir, "users.json", []models.User{user})
	writeLegacyJSON(t, dir, "sessions.json", []models.Session{sess})
	writeLegacyJSON(t, dir, "root_sessions.json", []models.RootSession{rs})
	writeLegacyJSON(t, dir, "undo_entries.json", []models.UndoEntry{undoEntry})
	writeLegacyJSON(t, dir, "audit_log.json", chain)
	writeLegacyJSON(t, dir, "snippets.json", []models.Snippet{snip})

	s, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer s.Close()

	if v := storeSchemaVersion(t, s); v != schemaVersion {
		t.Fatalf("schema_version = %d, want %d", v, schemaVersion)
	}

	// Backups exist and match the raw bytes.
	wantUsers := readJSONRaw(t, dir, "users.json")
	gotUsers, err := os.ReadFile(globBak(t, dir, "users.json")[0])
	if err != nil || string(gotUsers) != string(wantUsers) {
		t.Fatal("users.json backup missing or diverged")
	}

	// Users: case-insensitive lookup on the migrated row.
	got, err := s.GetUserByUsername("ADMIN")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if !got.CreatedAt.Equal(user.CreatedAt) || got.LinuxUser != "sysop" ||
		len(got.RecoveryCodes) != 2 || !got.TOTPEnabled {
		t.Fatalf("user diverged: %+v", got)
	}

	// Sessions + root session.
	se, err := s.GetSession("tok")
	if err != nil || !se.ExpiresAt.Equal(sess.ExpiresAt) {
		t.Fatalf("session diverged: %+v, %v", se, err)
	}
	rsGot, err := s.GetActiveRootSession("u-1")
	if err != nil || rsGot.ID != "r-1" {
		t.Fatalf("root session diverged: %+v, %v", rsGot, err)
	}

	// Undo + snippet.
	ue, err := s.GetUndoEntryByAuditLog("audit-3")
	if err != nil || ue.Type != models.UndoServiceToggle || ue.Metadata["unit"] != "nginx" {
		t.Fatalf("undo entry diverged: %+v, %v", ue, err)
	}
	snGot, err := s.GetSnippet("sn-1")
	if err != nil || snGot.Command != "ls" {
		t.Fatalf("snippet diverged: %+v, %v", snGot, err)
	}

	// Audit chain: verbatim seq/prev/hash, timestamps equal.
	all := s.AllAuditLogs()
	if len(all) != 3 {
		t.Fatalf("audit rows = %d, want 3", len(all))
	}
	for i, e := range all {
		want := chain[i]
		if e.Seq != want.Seq || e.PrevHash != want.PrevHash || e.Hash != want.Hash {
			t.Fatalf("audit row %d changed by migration: %+v", i, e)
		}
		if !e.Timestamp.Equal(want.Timestamp) {
			t.Fatalf("audit timestamp %d diverged: %v vs %v", i, e.Timestamp, want.Timestamp)
		}
	}
	if got := s.CountAuditLogs(); got != 3 {
		t.Fatalf("count = %d, want 3", got)
	}

	// Idempotency: re-opening must not re-migrate or duplicate rows.
	s2, err := Init(dir)
	if err != nil {
		t.Fatalf("re-Init: %v", err)
	}
	defer s2.Close()
	if got := s2.CountAuditLogs(); got != 3 {
		t.Fatalf("audit rows after re-open = %d, want 3", got)
	}
	if v := storeSchemaVersion(t, s2); v != schemaVersion {
		t.Fatalf("schema_version after re-open = %d", v)
	}
}

func TestFreshInstallStampsSchemaVersion(t *testing.T) {
	dir := t.TempDir()

	s, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if v := storeSchemaVersion(t, s); v != schemaVersion {
		t.Fatalf("schema_version = %d, want %d", v, schemaVersion)
	}
	if n := s.UserCount(); n != 0 {
		t.Fatalf("fresh users = %d, want 0", n)
	}
	s.Close()

	// Re-open: already stamped, no-op (no JSON present).
	s2, err := Init(dir)
	if err != nil {
		t.Fatalf("re-Init: %v", err)
	}
	defer s2.Close()
	if v := storeSchemaVersion(t, s2); v != schemaVersion {
		t.Fatalf("schema_version after re-open = %d", v)
	}
}

// A corrupt legacy collection aborts the migration with a clear error and
// rolls back; fixing the file and retrying succeeds (idempotent retry).
func TestMigrationRejectsCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "db"), 0700); err != nil {
		t.Fatal(err)
	}
	usersPath := filepath.Join(dir, "db", "users.json")
	if err := os.WriteFile(usersPath, []byte(`[{"id": "u-1", broken`), 0600); err != nil {
		t.Fatal(err)
	}

	if s, err := Init(dir); err == nil {
		s.Close()
		t.Fatal("Init with corrupt JSON: got nil error")
	} else {
		t.Logf("migration error (expected): %v", err)
	}

	// Fix the file: retry must import cleanly (nothing partial was committed).
	writeLegacyJSON(t, dir, "users.json", []models.User{{
		ID: "u-1", Username: "admin", PasswordHash: "ph",
		Role: models.RoleSuperuser, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}})
	s, err := Init(dir)
	if err != nil {
		t.Fatalf("retry after fix: %v", err)
	}
	defer s.Close()
	if v := storeSchemaVersion(t, s); v != schemaVersion {
		t.Fatalf("schema_version = %d, want %d", v, schemaVersion)
	}
	if _, err := s.GetUserByID("u-1"); err != nil {
		t.Fatalf("migrated user missing: %v", err)
	}
}

// A tampered audit chain (hash edited after the fact) must fail migration:
// the chain is verified before commit, so nothing is imported.
func TestMigrationRejectsTamperedChain(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "db"), 0700); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	writeLegacyJSON(t, dir, "users.json", []models.User{{
		ID: "u-1", Username: "admin", PasswordHash: "ph",
		Role: models.RoleSuperuser, CreatedAt: now, UpdatedAt: now,
	}})

	chain := legacyChain(now, 2)
	chain[1].Hash = "tampered" // edit after the fact: breaks recomputation
	writeLegacyJSON(t, dir, "audit_log.json", chain)

	s, err := Init(dir)
	if err == nil {
		s.Close()
		t.Fatal("Init with tampered chain: got nil error")
	}
	t.Logf("migration error (expected): %v", err)
}
