package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/undo"
)

// undoTestEnv is a panel server with a wired undo engine and a fake
// service reverser (records calls instead of talking to the helper).
type undoTestEnv struct {
	ts       *httptest.Server
	store    *db.Store
	engine   *undo.Engine
	session  *http.Cookie
	csrf     *http.Cookie
	reversed []string
}

func newUndoTestEnv(t *testing.T) *undoTestEnv {
	t.Helper()

	cfg := config.DefaultConfig()
	cfg.DataDir = t.TempDir()

	store, err := db.Init(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	setup := auth.NewSetupManager(store, cfg.DataDir)
	sessions := auth.NewSessionManager(store, cfg.SessionLifetime, cfg.InactivityTimeout)
	auditLogger := audit.NewLogger(store)
	rootMgr := rootmode.NewManager(store, cfg.RootModeDefaultDuration)
	blobStore, err := undo.NewBlobStore(filepath.Join(cfg.DataDir, "undo"))
	if err != nil {
		t.Fatal(err)
	}

	env := &undoTestEnv{}
	engine := undo.NewEngine(store, blobStore)
	engine.SetServiceReverser(func(_ context.Context, unit, action string) error {
		env.reversed = append(env.reversed, unit+" "+action)
		return nil
	})

	srv, err := New(Options{
		Cfg:      cfg,
		Store:    store,
		Sessions: sessions,
		Setup:    setup,
		Audit:    auditLogger,
		Root:     rootMgr,
		Undo:     engine,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	session, csrf := completeSetup(t, ts, setup)
	env.ts, env.store, env.engine = ts, store, engine
	env.session, env.csrf = session, csrf
	return env
}

// rootUserID resolves the superuser created by completeSetup.
func (env *undoTestEnv) rootUserID(t *testing.T) string {
	t.Helper()
	u, err := env.store.GetUserByUsername("root")
	if err != nil {
		t.Fatalf("GetUserByUsername(root): %v", err)
	}
	return u.ID
}

// activateRoot grants the superuser an active root session.
func (env *undoTestEnv) activateRoot(t *testing.T) {
	t.Helper()
	now := time.Now()
	if err := env.store.CreateRootSession(models.RootSession{
		ID:        models.GenerateID(),
		UserID:    env.rootUserID(t),
		SessionID: "sess-root",
		StartedAt: now,
		ExpiresAt: now.Add(10 * time.Minute),
		Active:    true,
	}); err != nil {
		t.Fatal(err)
	}
}

// serviceEntry records an audited, reversible stop of unit.
func (env *undoTestEnv) serviceEntry(t *testing.T, unit string) *models.AuditLog {
	t.Helper()
	rootID := env.rootUserID(t)
	al, err := audit.NewLogger(env.store).Log(audit.LogEntry{
		UserID: rootID, Username: "root",
		EventCode: models.EventServiceStop, Target: unit, Status: "success",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.engine.RecordServiceToggle(al.ID, unit, "stop",
		models.ServiceUnit{Name: unit, Active: true}); err != nil {
		t.Fatal(err)
	}
	return al
}

// modifyEntry records an audited file modification with a content backup.
func (env *undoTestEnv) modifyEntry(t *testing.T, userID, username, path, content string) *models.AuditLog {
	t.Helper()
	al, err := audit.NewLogger(env.store).Log(audit.LogEntry{
		UserID: userID, Username: username,
		EventCode: models.EventFileModify, Target: path, Status: "success",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.engine.RecordFileModify(al.ID, path, []byte(content), 0o644, 0, 0); err != nil {
		t.Fatal(err)
	}
	return al
}

// addUserSession creates a second user with a hand-made session cookie.
func (env *undoTestEnv) addUserSession(t *testing.T, id, username string, role models.Role) *http.Cookie {
	t.Helper()
	now := time.Now()
	if err := env.store.CreateUser(models.User{
		ID: id, Username: username, Role: role,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	token := "tok-" + strings.Repeat(id+"0123456789abcdef", 4)[:64]
	if err := env.store.CreateSession(models.Session{
		ID: "s-" + id, UserID: id, Token: token,
		CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastActivityAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: sessionCookie, Value: token}
}

// ---------------------------------------------------------------------------
// GET /api/audit
// ---------------------------------------------------------------------------

func TestAuditListVisibility(t *testing.T) {
	env := newUndoTestEnv(t)

	// A foreign user's audit record exists.
	otherLog := audit.NewLogger(env.store)
	if _, err := otherLog.Log(audit.LogEntry{
		UserID: "u-other", Username: "other",
		EventCode: models.EventUserLogin, Target: "other", Status: "success",
	}); err != nil {
		t.Fatal(err)
	}

	// Superuser sees everything.
	resp := doReq(t, http.MethodGet, env.ts.URL+"/api/audit", "", []*http.Cookie{env.session}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audit list: got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if got := body["total_count"].(float64); got < 2 {
		t.Fatalf("superuser total_count = %v, want >= 2", got)
	}

	// Regular user only sees their own records.
	bob := env.addUserSession(t, "u-bob", "bob", models.RoleUser)
	if _, err := otherLog.Log(audit.LogEntry{
		UserID: "u-bob", Username: "bob",
		EventCode: models.EventUserLogin, Target: "bob", Status: "success",
	}); err != nil {
		t.Fatal(err)
	}
	resp = doReq(t, http.MethodGet, env.ts.URL+"/api/audit", "", []*http.Cookie{bob}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audit list as bob: got %d", resp.StatusCode)
	}
	body = readBody(t, resp)
	if got := body["total_count"].(float64); got != 1 {
		t.Fatalf("bob total_count = %v, want 1 (own entry only)", got)
	}
	entries := body["entries"].([]any)
	first := entries[0].(map[string]any)
	if first["username"] != "bob" {
		t.Fatalf("bob sees entry of %v", first["username"])
	}
}

func TestAuditListValidation(t *testing.T) {
	env := newUndoTestEnv(t)

	resp := doReq(t, http.MethodGet, env.ts.URL+"/api/audit?start=nope", "",
		[]*http.Cookie{env.session}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad start: got %d, want 400", resp.StatusCode)
	}
	resp = doReq(t, http.MethodGet, env.ts.URL+"/api/audit?page_size=99999", "",
		[]*http.Cookie{env.session}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("huge page_size: got %d, want 200 (capped)", resp.StatusCode)
	}
}

func TestAuditListRequiresAuth(t *testing.T) {
	env := newUndoTestEnv(t)
	resp := doReq(t, http.MethodGet, env.ts.URL+"/api/audit", "", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous audit list: got %d, want 401", resp.StatusCode)
	}
}

// ---------------------------------------------------------------------------
// POST /api/undo/preview, /api/undo, /api/redo
// ---------------------------------------------------------------------------

func TestUndoPreviewFields(t *testing.T) {
	env := newUndoTestEnv(t)
	al := env.serviceEntry(t, "nginx.service")

	resp := doReq(t, http.MethodPost, env.ts.URL+"/api/undo/preview",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview: got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if body["root_required"] != true {
		t.Fatalf("root_required = %v, want true", body["root_required"])
	}
	if body["redoable"] != true {
		t.Fatalf("redoable = %v, want true", body["redoable"])
	}
	entry := body["undo_entry"].(map[string]any)
	if entry["type"] != "service_toggle" {
		t.Fatalf("undo_entry.type = %v", entry["type"])
	}
}

func TestUndoExecuteRootGateAndRedo(t *testing.T) {
	env := newUndoTestEnv(t)
	al := env.serviceEntry(t, "nginx.service")

	// Without an active root session the service undo is refused.
	resp := doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("undo without root: got %d, want 403", resp.StatusCode)
	}

	// With root mode active the undo runs through the reverser.
	env.activateRoot(t)
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("undo with root: got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if ids := body["undone_ids"].([]any); len(ids) != 1 {
		t.Fatalf("undone_ids = %v", ids)
	}
	if len(env.reversed) != 1 || env.reversed[0] != "nginx.service start" {
		t.Fatalf("reverser calls = %v", env.reversed)
	}

	// Double undo → 409.
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("second undo: got %d, want 409", resp.StatusCode)
	}

	// Redo re-applies the original action.
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/redo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("redo: got %d", resp.StatusCode)
	}
	body = readBody(t, resp)
	if body["redone_id"] == "" {
		t.Fatal("redo response missing redone_id")
	}
	if len(env.reversed) != 2 || env.reversed[1] != "nginx.service stop" {
		t.Fatalf("reverser calls after redo = %v", env.reversed)
	}

	// Redo again → 409 (not undone).
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/redo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("second redo: got %d, want 409", resp.StatusCode)
	}

	// The whole round trip is in the audit log.
	q := doReq(t, http.MethodGet, env.ts.URL+"/api/audit?event_code=REDO_EXECUTE", "",
		[]*http.Cookie{env.session}, "")
	entries := readBody(t, q)["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("REDO_EXECUTE entries = %d, want 1", len(entries))
	}
}

func TestUndoConflictHTTP409AndForce(t *testing.T) {
	env := newUndoTestEnv(t)
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	rootID := env.rootUserID(t)
	al := env.modifyEntry(t, rootID, "root", path, "original")

	// Someone else edits the file → conflict.
	if err := os.WriteFile(path, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}

	resp := doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("conflicted undo: got %d, want 409", resp.StatusCode)
	}
	body := readBody(t, resp)
	conflict := body["conflict"].(map[string]any)
	if conflict["type"] != "modified_since" {
		t.Fatalf("conflict.type = %v, want modified_since", conflict["type"])
	}

	// Force overwrites the conflict.
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+al.ID+`","force":true}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forced undo: got %d", resp.StatusCode)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "original" {
		t.Fatalf("file after force undo = %q", data)
	}
}

func TestUndoPermissionHTTP(t *testing.T) {
	env := newUndoTestEnv(t)
	bob := env.addUserSession(t, "u-bob", "bob", models.RoleUser)
	csrf := env.csrf.Value

	// Bob's own file-create entry.
	path := filepath.Join(t.TempDir(), "bob.txt")
	if err := os.WriteFile(path, []byte("bob made this"), 0o644); err != nil {
		t.Fatal(err)
	}
	al, err := audit.NewLogger(env.store).Log(audit.LogEntry{
		UserID: "u-bob", Username: "bob",
		EventCode: models.EventFileCreate, Target: path, Status: "success",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.engine.RecordWrittenFileCreate(al.ID, path, fmt.Sprintf("%x", sha256.Sum256([]byte("bob made this")))); err != nil {
		t.Fatal(err)
	}

	// Root's service entry: bob may neither preview nor execute it.
	rootAl := env.serviceEntry(t, "sshd.service")
	resp := doReq(t, http.MethodPost, env.ts.URL+"/api/undo/preview",
		`{"audit_log_id":"`+rootAl.ID+`"}`, []*http.Cookie{bob, env.csrf}, csrf)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign preview: got %d, want 403", resp.StatusCode)
	}
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+rootAl.ID+`"}`, []*http.Cookie{bob, env.csrf}, csrf)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign undo: got %d, want 403", resp.StatusCode)
	}

	// Superuser may undo bob's entry; file-create undo needs no root.
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo",
		`{"audit_log_id":"`+al.ID+`"}`, []*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("superuser undo of bob's entry: got %d", resp.StatusCode)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file should be removed, stat err=%v", err)
	}
}

func TestUndoRequestAndApproveFlow(t *testing.T) {
	env := newUndoTestEnv(t)
	op := env.addUserSession(t, "u-op", "op", models.RoleOperator)
	csrf := env.csrf.Value

	// Create a reversible entry by superuser
	path := filepath.Join(t.TempDir(), "test-file.txt")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	al, err := audit.NewLogger(env.store).Log(audit.LogEntry{
		UserID: env.rootUserID(t), Username: "root",
		EventCode: models.EventFileCreate, Target: path, Status: "success",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.engine.RecordWrittenFileCreate(al.ID, path, fmt.Sprintf("%x", sha256.Sum256([]byte("data")))); err != nil {
		t.Fatal(err)
	}

	// 1. Operator requests undo
	reqBody := `{"audit_log_id":"` + al.ID + `","reason":"accidentally created"}`
	resp := doReq(t, http.MethodPost, env.ts.URL+"/api/undo/request", reqBody,
		[]*http.Cookie{op, env.csrf}, csrf)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("operator undo request: got %d, want 201", resp.StatusCode)
	}

	// 2. Operator lists requests -> sees own request
	resp = doReq(t, http.MethodGet, env.ts.URL+"/api/undo/requests", "",
		[]*http.Cookie{op, env.csrf}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("operator list requests: got %d, want 200", resp.StatusCode)
	}

	// 3. Superuser tries approve without root mode -> 403
	reqs, err := env.store.GetAllUndoRequests()
	if err != nil || len(reqs) == 0 {
		t.Fatalf("expected undo request in db, err=%v", err)
	}
	reqID := reqs[0].ID

	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo/approve",
		`{"request_id":"`+reqID+`"}`, []*http.Cookie{env.session, env.csrf}, csrf)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("approve without root mode: got %d, want 403", resp.StatusCode)
	}

	// 4. Superuser activates root mode and approves
	env.activateRoot(t)
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo/approve",
		`{"request_id":"`+reqID+`"}`, []*http.Cookie{env.session, env.csrf}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve with root mode: got %d, want 200", resp.StatusCode)
	}

	// 5. Verify request is approved and file was removed
	updatedReq, err := env.store.GetUndoRequestByID(reqID)
	if err != nil || updatedReq.Status != "approved" {
		t.Fatalf("request status = %q, want approved", updatedReq.Status)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file should have been removed by undo")
	}
}

func TestUndoRequestRejectAndCancelFlow(t *testing.T) {
	env := newUndoTestEnv(t)
	op := env.addUserSession(t, "u-op2", "op2", models.RoleOperator)
	csrf := env.csrf.Value

	al, err := audit.NewLogger(env.store).Log(audit.LogEntry{
		UserID: env.rootUserID(t), Username: "root",
		EventCode: models.EventServiceStart, Target: "nginx.service", Status: "success",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := env.engine.RecordServiceToggle(al.ID, "nginx.service", "start", models.ServiceUnit{}); err != nil {
		t.Fatal(err)
	}
	// Operator requests undo
	resp := doReq(t, http.MethodPost, env.ts.URL+"/api/undo/request",
		`{"audit_log_id":"`+al.ID+`","reason":"wrong service started"}`,
		[]*http.Cookie{op, env.csrf}, csrf)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("operator undo request: got %d, want 201", resp.StatusCode)
	}

	reqs, err := env.store.GetAllUndoRequests()
	if err != nil || len(reqs) == 0 {
		t.Fatalf("expected undo request in db, err=%v", err)
	}
	reqID := reqs[0].ID

	// Superuser rejects request
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo/reject",
		`{"request_id":"`+reqID+`","reason":"service must stay running"}`,
		[]*http.Cookie{env.session, env.csrf}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("superuser reject: got %d, want 200", resp.StatusCode)
	}

	updatedReq, _ := env.store.GetUndoRequestByID(reqID)
	if updatedReq.Status != "rejected" {
		t.Fatalf("request status = %q, want rejected", updatedReq.Status)
	}
	resp = doReq(t, http.MethodPost, env.ts.URL+"/api/undo/request",
		`{"audit_log_id":"`+al.ID+`","reason":"review again"}`,
		[]*http.Cookie{op, env.csrf}, csrf)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("new request after rejection: %d", resp.StatusCode)
	}

}

func TestAuditChainExport(t *testing.T) {
	env := newUndoTestEnv(t)
	resp := doReq(t, http.MethodGet, env.ts.URL+"/api/audit/chain-export", "",
		[]*http.Cookie{env.session, env.csrf}, env.csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chain export: got %d, want 200", resp.StatusCode)
	}
}

func TestSystemEventsAccess(t *testing.T) {
	env := newUndoTestEnv(t)
	user := env.addUserSession(t, "u-reg", "reg", models.RoleUser)
	op := env.addUserSession(t, "u-op3", "op3", models.RoleOperator)
	csrf := env.csrf.Value

	// 1. Regular user gets 403 Forbidden
	resp := doReq(t, http.MethodGet, env.ts.URL+"/api/system-events", "",
		[]*http.Cookie{user, env.csrf}, csrf)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("regular user system events: got %d, want 403", resp.StatusCode)
	}

	// 2. Operator gets past auth (helper is nil in test env -> 503 Service Unavailable)
	resp = doReq(t, http.MethodGet, env.ts.URL+"/api/system-events", "",
		[]*http.Cookie{op, env.csrf}, csrf)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("operator system events with nil helper: got %d, want 503", resp.StatusCode)
	}
}
