package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/transfer"
	"github.com/atlas-panel/atlas/internal/undo"
)

// filesTestEnv is a panel server with a sandboxed file root.
type filesTestEnv struct {
	ts      *httptest.Server
	root    string
	session *http.Cookie
	csrf    *http.Cookie
}

func newFilesTestEnv(t *testing.T) *filesTestEnv {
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
	engine := undo.NewEngine(store, blobStore)

	root := t.TempDir()
	fm, err := filemanager.New([]string{root}, filemanager.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	transferStore, err := transfer.NewStore(filepath.Join(cfg.DataDir, "uploads"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	srv, err := New(Options{
		Cfg:       cfg,
		Store:     store,
		Sessions:  sessions,
		Setup:     setup,
		Audit:     auditLogger,
		Root:      rootMgr,
		Undo:      engine,
		Files:     fm,
		Transfers: transferStore,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	session, csrf := completeSetup(t, ts, setup)
	return &filesTestEnv{ts: ts, root: root, session: session, csrf: csrf}
}

// realRoot returns the symlink-resolved root path (macOS /var -> /private/var).
func (env *filesTestEnv) realRoot() string {
	if resolved, err := filepath.EvalSymlinks(env.root); err == nil {
		return resolved
	}
	return env.root
}

// authed posts/gets with session+CSRF cookies on the test server.
func (env *filesTestEnv) authed(t *testing.T, method, path, body string) *http.Response {
	t.Helper()
	cookies := []*http.Cookie{env.csrf}
	csrf := env.csrf.Value
	if method == http.MethodGet {
		cookies = []*http.Cookie{env.session}
		csrf = ""
	} else {
		cookies = []*http.Cookie{env.session, env.csrf}
	}
	return doReq(t, method, env.ts.URL+path, body, cookies, csrf)
}

func (env *filesTestEnv) write(t *testing.T, path, content string) map[string]any {
	t.Helper()
	body, err := json.Marshal(map[string]string{"path": path, "content": content})
	if err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodPost, "/api/files/write", string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("write %s: got %d", path, resp.StatusCode)
	}
	return readBody(t, resp)
}

// undo executes the undo API for an audit id and fails the test on error.
func (env *filesTestEnv) undo(t *testing.T, auditID string) error {
	t.Helper()
	body, err := json.Marshal(map[string]string{"audit_log_id": auditID})
	if err != nil {
		return err
	}
	resp := env.authed(t, http.MethodPost, "/api/undo", string(body))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("undo %s: got %d", auditID, resp.StatusCode)
	}
	return nil
}

// upload posts a multipart file into the given directory.
func (env *filesTestEnv) upload(t *testing.T, dest, content string) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filepath.Base(dest))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := mw.WriteField("dir", filepath.Dir(dest)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, env.ts.URL+"/api/files/upload", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set(csrfHeader, env.csrf.Value)
	req.AddCookie(env.session)
	req.AddCookie(env.csrf)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestFileListAuthAndTraversal(t *testing.T) {
	env := newFilesTestEnv(t)

	// 1. Anonymous list is rejected.
	resp := doReq(t, http.MethodGet, env.ts.URL+"/api/files/list?path="+env.root+"/", "", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous list: got %d, want 401", resp.StatusCode)
	}

	// 2. Roots are listed without a path.
	resp = env.authed(t, http.MethodGet, "/api/files/list", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("roots: got %d", resp.StatusCode)
	}

	// 3. Traversal outside the sandbox is rejected.
	resp = env.authed(t, http.MethodGet, "/api/files/list?path="+env.root+"/../..", "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("traversal: got %d, want 400", resp.StatusCode)
	}

	// 4. A seeded file appears in the listing.
	if err := os.WriteFile(filepath.Join(env.root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp = env.authed(t, http.MethodGet, "/api/files/list?path="+env.root+"/", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("seeded list: got %d", resp.StatusCode)
	}
	if got := readBody(t, resp)["entries"]; got == nil {
		t.Fatal("entries missing")
	}
}

func TestFileWriteReadPreviewUndo(t *testing.T) {
	env := newFilesTestEnv(t)
	p := filepath.Join(env.root, "note.txt")

	// 1. Create + verify audit trail reference.
	created := env.write(t, p, "first")
	if created["created"] != true {
		t.Fatalf("created = %v", created)
	}
	auditID, _ := created["audit_id"].(string)
	if auditID == "" {
		t.Fatal("audit_id missing")
	}

	// 2. Full read returns the content.
	resp := env.authed(t, http.MethodGet, "/api/files/read?path="+p, "")
	if resp.StatusCode != http.StatusOK || readBody(t, resp)["content"] != "first" {
		t.Fatalf("read: got %d", resp.StatusCode)
	}

	// 3. Preview reports text kind.
	resp = env.authed(t, http.MethodGet, "/api/files/preview?path="+p, "")
	if resp.StatusCode != http.StatusOK || readBody(t, resp)["kind"] != "text" {
		t.Fatalf("preview: got %d", resp.StatusCode)
	}

	// 4. Modify returns a reversible record.
	edited := env.write(t, p, "second")
	if edited["reversible"] != true {
		t.Fatalf("edit reversible = %v", edited)
	}

	// 5. Delete + undo restores the file.
	delBody, err := json.Marshal(map[string]string{"path": p})
	if err != nil {
		t.Fatal(err)
	}
	resp = env.authed(t, http.MethodPost, "/api/files/delete", string(delBody))
	delBody2 := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || delBody2["reversible"] != true {
		t.Fatalf("delete: got %d", resp.StatusCode)
	}
	delAuditID, _ := delBody2["audit_id"].(string)

	undoBody, err := json.Marshal(map[string]string{"audit_log_id": delAuditID})
	if err != nil {
		t.Fatal(err)
	}
	resp = env.authed(t, http.MethodPost, "/api/undo", string(undoBody))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("undo delete: got %d", resp.StatusCode)
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "second" {
		t.Fatalf("undo restore: %q err=%v", data, err)
	}
}
