package db

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	return s
}

// ---------------------------------------------------------------------------
// Users
// ---------------------------------------------------------------------------

func TestUserCRUD(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()

	u := models.User{ID: "u-1", Username: "admin", Role: models.RoleSuperuser,
		CreatedAt: now, UpdatedAt: now}
	if err := s.CreateUser(u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Duplicate username is rejected case-insensitively.
	if err := s.CreateUser(models.User{ID: "u-2", Username: "ADMIN", Role: models.RoleAdmin}); err != ErrAlreadyExists {
		t.Fatalf("duplicate username: got %v, want ErrAlreadyExists", err)
	}

	got, err := s.GetUserByID("u-1")
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if got.Username != "admin" || got.Role != models.RoleSuperuser {
		t.Fatalf("GetUserByID = %+v", got)
	}

	byName, err := s.GetUserByUsername("Admin")
	if err != nil {
		t.Fatalf("GetUserByUsername (case-insensitive): %v", err)
	}
	if byName.ID != "u-1" {
		t.Fatalf("GetUserByUsername.ID = %q, want u-1", byName.ID)
	}

	if _, err := s.GetUserByID("nope"); err != ErrNotFound {
		t.Fatalf("GetUserByID(missing) = %v, want ErrNotFound", err)
	}
	if _, err := s.GetUserByUsername("nope"); err != ErrNotFound {
		t.Fatalf("GetUserByUsername(missing) = %v, want ErrNotFound", err)
	}

	upd := *got
	upd.Role = models.RoleAdmin
	upd.UpdatedAt = now.Add(time.Second)
	if err := s.UpdateUser(upd); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	got2, _ := s.GetUserByID("u-1")
	if got2.Role != models.RoleAdmin {
		t.Fatalf("role after update = %q, want admin", got2.Role)
	}
	if err := s.UpdateUser(models.User{ID: "ghost"}); err != ErrNotFound {
		t.Fatalf("UpdateUser(missing) = %v, want ErrNotFound", err)
	}

	if s.UserCount() != 1 {
		t.Fatalf("UserCount = %d, want 1", s.UserCount())
	}
	users, err := s.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("ListUsers = %d users, err %v", len(users), err)
	}

	if err := s.DeleteUser("u-1"); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if err := s.DeleteUser("u-1"); err != ErrNotFound {
		t.Fatalf("DeleteUser(missing) = %v, want ErrNotFound", err)
	}
	if s.UserCount() != 0 {
		t.Fatalf("UserCount after delete = %d, want 0", s.UserCount())
	}
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

func TestSessionCRUD(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()

	sess := models.Session{ID: "s1", UserID: "u1", Token: "tok-1",
		IPAddress: "127.0.0.1", CreatedAt: now,
		ExpiresAt: now.Add(time.Hour), LastActivityAt: now}
	if err := s.CreateSession(sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := s.GetSession("tok-1")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.ID != "s1" {
		t.Fatalf("GetSession.ID = %q, want s1", got.ID)
	}
	if _, err := s.GetSession("nope"); err != ErrNotFound {
		t.Fatalf("GetSession(missing) = %v, want ErrNotFound", err)
	}

	bumped := *got
	bumped.LastActivityAt = now.Add(time.Minute)
	if err := s.UpdateSession(bumped); err != nil {
		t.Fatalf("UpdateSession: %v", err)
	}
	got2, _ := s.GetSession("tok-1")
	if !got2.LastActivityAt.Equal(bumped.LastActivityAt) {
		t.Fatalf("LastActivityAt = %v, want %v", got2.LastActivityAt, bumped.LastActivityAt)
	}
	if err := s.UpdateSession(models.Session{ID: "ghost"}); err != ErrNotFound {
		t.Fatalf("UpdateSession(missing) = %v, want ErrNotFound", err)
	}

	// CleanExpiredSessions removes only expired sessions.
	expired := models.Session{ID: "s2", Token: "tok-2", UserID: "u1",
		CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Hour),
		LastActivityAt: now.Add(-2 * time.Hour)}
	if err := s.CreateSession(expired); err != nil {
		t.Fatalf("CreateSession(expired): %v", err)
	}
	removed, err := s.CleanExpiredSessions()
	if err != nil || removed != 1 {
		t.Fatalf("CleanExpiredSessions = %d, %v; want 1, nil", removed, err)
	}
	if _, err := s.GetSession("tok-2"); err != ErrNotFound {
		t.Fatalf("expired session still present: %v", err)
	}
	if _, err := s.GetSession("tok-1"); err != nil {
		t.Fatalf("active session removed: %v", err)
	}

	if err := s.DeleteSession("tok-1"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if err := s.DeleteSession("tok-1"); err != ErrNotFound {
		t.Fatalf("DeleteSession(missing) = %v, want ErrNotFound", err)
	}
}

// ---------------------------------------------------------------------------
// Root sessions
// ---------------------------------------------------------------------------

func TestRootSessionLifecycle(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()

	rs := models.RootSession{ID: "r1", UserID: "u1", SessionID: "sess1",
		StartedAt: now, ExpiresAt: now.Add(10 * time.Minute), Active: true}
	if err := s.CreateRootSession(rs); err != nil {
		t.Fatalf("CreateRootSession: %v", err)
	}

	got, err := s.GetActiveRootSession("u1")
	if err != nil {
		t.Fatalf("GetActiveRootSession: %v", err)
	}
	if !got.Active || got.ID != "r1" {
		t.Fatalf("GetActiveRootSession = %+v", got)
	}
	if _, err := s.GetActiveRootSession("ghost"); err != ErrNotFound {
		t.Fatalf("GetActiveRootSession(missing) = %v, want ErrNotFound", err)
	}

	if err := s.EndRootSession("u1"); err != nil {
		t.Fatalf("EndRootSession: %v", err)
	}
	if _, err := s.GetActiveRootSession("u1"); err != ErrNotFound {
		t.Fatalf("session still active after end: %v", err)
	}
	if err := s.EndRootSession("u1"); err != ErrNotFound {
		t.Fatalf("EndRootSession(twice) = %v, want ErrNotFound", err)
	}

	// An expired-but-active session is never returned as active.
	expired := models.RootSession{ID: "r2", UserID: "u2", SessionID: "sess2",
		StartedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute), Active: true}
	if err := s.CreateRootSession(expired); err != nil {
		t.Fatalf("CreateRootSession(expired): %v", err)
	}
	if _, err := s.GetActiveRootSession("u2"); err != ErrNotFound {
		t.Fatalf("expired root session returned as active: %v", err)
	}

	// CleanupExpired marks expired active sessions inactive without error.
	if err := s.CleanExpiredRootSessions(); err != nil {
		t.Fatalf("CleanExpiredRootSessions: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Audit logs
// ---------------------------------------------------------------------------

func TestAuditLogSequenceAndLookup(t *testing.T) {
	s := newTestStore(t)
	for i := 0; i < 3; i++ {
		if err := s.AppendAuditLog(models.AuditLog{
			ID: models.GenerateID(), Hash: fmt.Sprintf("hash-%d", i),
			Timestamp: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("AppendAuditLog[%d]: %v", i, err)
		}
	}

	all := s.AllAuditLogs()
	if len(all) != 3 {
		t.Fatalf("AllAuditLogs = %d, want 3", len(all))
	}
	for i, e := range all {
		if e.Seq != int64(i+1) {
			t.Fatalf("entry %d Seq = %d, want %d", i, e.Seq, i+1)
		}
	}

	last, err := s.GetLastAuditLog()
	if err != nil || last.Seq != 3 {
		t.Fatalf("GetLastAuditLog = %+v, %v", last, err)
	}
	if _, err := s.GetAuditLogBySeq(2); err != nil {
		t.Fatalf("GetAuditLogBySeq(2): %v", err)
	}
	if _, err := s.GetAuditLogBySeq(99); err != ErrNotFound {
		t.Fatalf("GetAuditLogBySeq(99) = %v, want ErrNotFound", err)
	}
	if s.CountAuditLogs() != 3 {
		t.Fatalf("CountAuditLogs = %d, want 3", s.CountAuditLogs())
	}

	// AllAuditLogs must return a copy — mutating it must not affect the store.
	all[0].Target = "mutated"
	if s.AllAuditLogs()[0].Target == "mutated" {
		t.Fatal("AllAuditLogs returned a shared slice")
	}

	// GetLastAuditLog on an empty store.
	fresh := newTestStore(t)
	if _, err := fresh.GetLastAuditLog(); err != ErrNotFound {
		t.Fatalf("GetLastAuditLog(empty) = %v, want ErrNotFound", err)
	}
}

func TestGetAuditLogsFiltersAndPagination(t *testing.T) {
	s := newTestStore(t)
	base := time.Now().Add(-24 * time.Hour)

	appendLog := func(user string, ev models.EventCode, root bool, target string, ts time.Time) {
		t.Helper()
		if err := s.AppendAuditLog(models.AuditLog{
			ID: models.GenerateID(), Hash: models.GenerateID(), Timestamp: ts,
			UserID: user, Username: user, RootMode: root, EventCode: ev,
			Target: target, Status: "success", IPAddress: "127.0.0.1",
		}); err != nil {
			t.Fatalf("AppendAuditLog: %v", err)
		}
	}

	appendLog("u1", models.EventRootModeStart, true, "panel", base)
	appendLog("u1", models.EventServiceStart, false, "nginx.service", base.Add(time.Hour))
	appendLog("u2", models.EventServiceStop, false, "crond.service", base.Add(2*time.Hour))
	appendLog("u2", models.EventServiceRestart, true, "nginx.service", base.Add(3*time.Hour))
	appendLog("u1", models.EventUserLogin, false, "panel", base.Add(4*time.Hour))

	check := func(name string, f AuditLogFilter, wantTotal int64, wantLen int) []models.AuditLog {
		t.Helper()
		entries, total, err := s.GetAuditLogs(f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if total != wantTotal {
			t.Fatalf("%s: total = %d, want %d", name, total, wantTotal)
		}
		if len(entries) != wantLen {
			t.Fatalf("%s: len = %d, want %d", name, len(entries), wantLen)
		}
		return entries
	}

	check("UserID", AuditLogFilter{UserID: "u1"}, 3, 3)
	check("EventCode", AuditLogFilter{EventCode: "SERVICE_START"}, 1, 1)
	check("RootModeOnly", AuditLogFilter{RootModeOnly: true}, 2, 2)
	check("SearchTarget (case-insensitive)", AuditLogFilter{SearchTarget: "NGINX"}, 2, 2)

	start := base.Add(time.Hour)
	end := base.Add(2 * time.Hour)
	check("time window", AuditLogFilter{StartTime: &start, EndTime: &end}, 2, 2)

	// Reverse chronological order: newest (last appended) first.
	newest := check("page 1", AuditLogFilter{Page: 1, PageSize: 2}, 5, 2)
	if newest[0].EventCode != models.EventUserLogin {
		t.Fatalf("newest entry = %s, want USER_LOGIN", newest[0].EventCode)
	}
	lastPage := check("page 3", AuditLogFilter{Page: 3, PageSize: 2}, 5, 1)
	if lastPage[0].EventCode != models.EventRootModeStart {
		t.Fatalf("oldest entry = %s, want ROOT_MODE_START", lastPage[0].EventCode)
	}
	check("page beyond range", AuditLogFilter{Page: 10, PageSize: 2}, 5, 0)

	// Defaults: page 1, page size 50.
	check("defaults", AuditLogFilter{}, 5, 5)
}

// ---------------------------------------------------------------------------
// Undo entries
// ---------------------------------------------------------------------------

func TestUndoEntriesLifecycle(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()

	mk := func(id, hash string, expires time.Time, undone bool) models.UndoEntry {
		return models.UndoEntry{
			ID: id, AuditLogID: "a-" + id, Type: models.UndoServiceToggle,
			BackupBlobHash: hash, CreatedAt: now, ExpiresAt: expires,
			Undone: undone, Metadata: map[string]string{"unit": "nginx.service"},
		}
	}
	entries := []models.UndoEntry{
		mk("e1", "hash-active", now.Add(time.Hour), false),
		mk("e2", "hash-undone", now.Add(time.Hour), true),
		mk("e3", "hash-expired", now.Add(-time.Hour), false),
	}
	for _, e := range entries {
		if err := s.CreateUndoEntry(e); err != nil {
			t.Fatalf("CreateUndoEntry(%s): %v", e.ID, err)
		}
	}

	got, err := s.GetUndoEntry("e1")
	if err != nil {
		t.Fatalf("GetUndoEntry: %v", err)
	}
	if got.Type != models.UndoServiceToggle || got.Metadata["unit"] != "nginx.service" {
		t.Fatalf("GetUndoEntry = %+v", got)
	}
	if _, err := s.GetUndoEntry("nope"); err != ErrNotFound {
		t.Fatalf("GetUndoEntry(missing) = %v, want ErrNotFound", err)
	}

	if err := s.MarkUndone("e1"); err != nil {
		t.Fatalf("MarkUndone: %v", err)
	}
	got, _ = s.GetUndoEntry("e1")
	if !got.Undone {
		t.Fatal("e1 not marked undone")
	}
	if err := s.MarkUndone("nope"); err != ErrNotFound {
		t.Fatalf("MarkUndone(missing) = %v, want ErrNotFound", err)
	}

	// Reverse chronological (insertion order reversed), default pagination.
	list, total, err := s.ListUndoEntries(0, 0)
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("ListUndoEntries defaults = %d/%d, err %v", len(list), total, err)
	}
	if list[0].ID != "e3" || list[2].ID != "e1" {
		t.Fatalf("list order = [%s %s %s], want [e3 e2 e1]", list[0].ID, list[1].ID, list[2].ID)
	}
	page2, total, err := s.ListUndoEntries(2, 2)
	if err != nil || total != 3 || len(page2) != 1 || page2[0].ID != "e1" {
		t.Fatalf("page 2 = %+v (total %d), err %v", page2, total, err)
	}
	empty, total, err := s.ListUndoEntries(9, 2)
	if err != nil || total != 3 || empty != nil {
		t.Fatalf("page beyond = %+v (total %d), err %v", empty, total, err)
	}

	// ActiveBlobHashes: undone entries are excluded; an expired-but-not-yet-
	// cleaned entry still counts until CleanExpiredUndoEntries runs.
	refs, err := s.ActiveBlobHashes()
	if err != nil {
		t.Fatal(err)
	}
	if refs["hash-active"] {
		t.Fatal("undone entry's blob must not be referenced")
	}
	if refs["hash-undone"] {
		t.Fatal("undone entry's blob must not be referenced")
	}
	if !refs["hash-expired"] {
		t.Fatal("expired-but-present entry still referenced until cleanup")
	}

	removed, err := s.CleanExpiredUndoEntries()
	if err != nil || removed != 1 {
		t.Fatalf("CleanExpiredUndoEntries = %d, %v; want 1, nil", removed, err)
	}
	if _, err := s.GetUndoEntry("e3"); err != ErrNotFound {
		t.Fatalf("expired entry still present: %v", err)
	}
	if _, err := s.GetUndoEntry("e1"); err != nil {
		t.Fatalf("active entry removed: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Snippets
// ---------------------------------------------------------------------------

func TestSnippets(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()

	sn := models.Snippet{ID: "sn1", UserID: "u1", Title: "Restart nginx",
		Command: "systemctl restart nginx", CreatedAt: now}
	if err := s.CreateSnippet(sn); err != nil {
		t.Fatalf("CreateSnippet: %v", err)
	}
	other := models.Snippet{ID: "sn2", UserID: "u2", Title: "Other",
		Command: "ls", CreatedAt: now}
	if err := s.CreateSnippet(other); err != nil {
		t.Fatalf("CreateSnippet(other): %v", err)
	}

	got, err := s.GetSnippet("sn1")
	if err != nil || got.Command != "systemctl restart nginx" {
		t.Fatalf("GetSnippet = %+v, %v", got, err)
	}
	if _, err := s.GetSnippet("nope"); err != ErrNotFound {
		t.Fatalf("GetSnippet(missing) = %v, want ErrNotFound", err)
	}

	byUser, err := s.ListSnippetsByUser("u1")
	if err != nil || len(byUser) != 1 || byUser[0].ID != "sn1" {
		t.Fatalf("ListSnippetsByUser = %+v, %v", byUser, err)
	}

	if err := s.DeleteSnippet("sn1"); err != nil {
		t.Fatalf("DeleteSnippet: %v", err)
	}
	if err := s.DeleteSnippet("sn1"); err != ErrNotFound {
		t.Fatalf("DeleteSnippet(missing) = %v, want ErrNotFound", err)
	}
}

// ---------------------------------------------------------------------------
// Persistence & concurrency
// ---------------------------------------------------------------------------

func TestPersistenceAcrossReinit(t *testing.T) {
	dir := t.TempDir()
	s, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}

	if err := s.CreateUser(models.User{ID: "u1", Username: "admin",
		Role: models.RoleSuperuser, CreatedAt: time.Now()}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := s.AppendAuditLog(models.AuditLog{
			ID: models.GenerateID(), Hash: fmt.Sprintf("h-%d", i),
			Timestamp: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("AppendAuditLog: %v", err)
		}
	}

	// Re-open the same data directory.
	s2, err := Init(dir)
	if err != nil {
		t.Fatalf("re-Init: %v", err)
	}
	if _, err := s2.GetUserByID("u1"); err != nil {
		t.Fatalf("user not persisted: %v", err)
	}
	if s2.CountAuditLogs() != 2 {
		t.Fatalf("audit logs not persisted: %d", s2.CountAuditLogs())
	}

	// The sequence counter must survive the restart.
	if err := s2.AppendAuditLog(models.AuditLog{
		ID: models.GenerateID(), Hash: "h-2", Timestamp: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("AppendAuditLog after restart: %v", err)
	}
	last, err := s2.GetLastAuditLog()
	if err != nil || last.Seq != 3 {
		t.Fatalf("seq after restart = %d (err %v), want 3", last.Seq, err)
	}
}

func TestConcurrentAuditAppends(t *testing.T) {
	s := newTestStore(t)

	const goroutines = 4
	const perGoroutine = 10
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				if err := s.AppendAuditLog(models.AuditLog{
					ID:        models.GenerateID(),
					Hash:      fmt.Sprintf("h-%d-%d", g, i),
					Timestamp: time.Now().UTC(),
				}); err != nil {
					t.Errorf("AppendAuditLog: %v", err)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	want := goroutines * perGoroutine
	if s.CountAuditLogs() != int64(want) {
		t.Fatalf("CountAuditLogs = %d, want %d", s.CountAuditLogs(), want)
	}
	seen := make(map[int64]bool, want)
	for _, e := range s.AllAuditLogs() {
		if seen[e.Seq] {
			t.Fatalf("duplicate seq %d", e.Seq)
		}
		seen[e.Seq] = true
	}
	if len(seen) != want {
		t.Fatalf("unique seqs = %d, want %d", len(seen), want)
	}
}
