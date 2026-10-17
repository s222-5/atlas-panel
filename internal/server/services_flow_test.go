package server

import (
	"context"
	"fmt"
	"net"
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
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/services"
	"github.com/atlas-panel/atlas/internal/undo"
)

// fakeSystemctl simulates systemd for helper-side service tests (macOS and
// systemd-less hosts cannot run the real thing).
type fakeSystemctl struct {
	active  bool
	enabled bool
}

func (f *fakeSystemctl) run(_ context.Context, name string, args ...string) ([]byte, error) {
	if name != "systemctl" {
		return nil, fmt.Errorf("unexpected command %q", name)
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("no args")
	}
	switch args[0] {
	case "list-units":
		activeState, sub := "inactive", "dead"
		if f.active {
			activeState, sub = "active", "running"
		}
		return []byte(fmt.Sprintf(
			"nginx.service loaded %s %s Nginx HTTP Server\n", activeState, sub)), nil
	case "list-unit-files":
		st := "disabled"
		if f.enabled {
			st = "enabled"
		}
		return []byte(fmt.Sprintf("nginx.service %s enabled\n", st)), nil
	case "show":
		if args[1] == "missing.service" {
			return []byte("Id=missing.service\nLoadState=not-found\n" +
				"ActiveState=inactive\nSubState=dead\nUnitFileState=\n"), nil
		}
		activeState, sub := "inactive", "dead"
		if f.active {
			activeState, sub = "active", "running"
		}
		fileState := "disabled"
		if f.enabled {
			fileState = "enabled"
		}
		return []byte(fmt.Sprintf(
			"Id=%s\nDescription=Nginx HTTP Server\nLoadState=loaded\n"+
				"ActiveState=%s\nSubState=%s\nUnitFileState=%s\n",
			args[1], activeState, sub, fileState)), nil
	case "start", "restart":
		f.active = true
		return []byte{}, nil
	case "stop":
		f.active = false
		return []byte{}, nil
	case "enable":
		f.enabled = true
		return []byte{}, nil
	case "disable":
		f.enabled = false
		return []byte{}, nil
	}
	return nil, fmt.Errorf("unexpected args %v", args)
}

// newServiceTestEnv boots the panel together with a live helper IPC server
// backed by the fake systemctl.
func newServiceTestEnv(t *testing.T) (*httptest.Server, *auth.SetupManager, *db.Store, *undo.Engine) {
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
	root := rootmode.NewManager(store, cfg.RootModeDefaultDuration)

	blobStore, err := undo.NewBlobStore(filepath.Join(cfg.DataDir, "undo"))
	if err != nil {
		t.Fatal(err)
	}
	undoEngine := undo.NewEngine(store, blobStore)

	key, err := ipc.LoadOrCreateKey(filepath.Join(cfg.DataDir, "ipc.key"))
	if err != nil {
		t.Fatal(err)
	}
	// Keep the socket path short: some platforms (macOS) cap unix socket
	// paths at ~104 characters and t.TempDir() can be long.
	sockDir, err := os.MkdirTemp("", "atlas-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "h.sock")
	helper, err := ipc.NewServer(sock, key)
	if err != nil {
		t.Fatal(err)
	}
	services.Register(helper, services.NewManager((&fakeSystemctl{}).run))

	hctx, hcancel := context.WithCancel(context.Background())
	helperDone := make(chan error, 1)
	go func() { helperDone <- helper.ListenAndServe(hctx) }()
	t.Cleanup(func() {
		hcancel()
		select {
		case <-helperDone:
		case <-time.After(3 * time.Second):
			// A failed listen is already reported by waitForSocket.
		}
	})
	waitForSocket(t, sock, helperDone)

	client, err := ipc.NewClient(sock, key)
	if err != nil {
		t.Fatal(err)
	}
	undoEngine.SetServiceReverser(func(ctx context.Context, unit, action string) error {
		var resp ipc.ServiceActionResponse
		return client.Call(ctx, ipc.RequestMeta{RootMode: true},
			ipc.TypeServiceAction,
			ipc.ServiceActionRequest{Unit: unit, Action: action}, &resp)
	})

	srv, err := New(Options{
		Cfg:      cfg,
		Store:    store,
		Sessions: sessions,
		Setup:    setup,
		Audit:    auditLogger,
		Root:     root,
		IPC:      client,
		Undo:     undoEngine,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, setup, store, undoEngine
}

// waitForSocket waits until the helper socket accepts connections, failing
// fast if the helper exits with an error.
func waitForSocket(t *testing.T, path string, helperDone <-chan error) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-helperDone:
			t.Fatalf("helper listen failed: %v", err)
		default:
		}
		conn, err := net.DialTimeout("unix", path, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("helper socket %s not ready", path)
}

func TestServiceListAndActionFlow(t *testing.T) {
	ts, setup, store, _ := newServiceTestEnv(t)
	session, csrf := completeSetup(t, ts, setup)

	// 1. Listing works without root mode (§7) and shows the unit.
	resp := doReq(t, http.MethodGet, ts.URL+"/api/services", "",
		[]*http.Cookie{session}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: got %d", resp.StatusCode)
	}
	list, _ := readBody(t, resp)["services"].([]any)
	if len(list) != 1 {
		t.Fatalf("services = %v, want 1 entry", list)
	}
	unit, _ := list[0].(map[string]any)
	if unit["name"] != "nginx.service" || unit["active"] != false {
		t.Fatalf("unit = %v", unit)
	}

	// 2. Action without root mode → 403 + denied audit entry.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"start"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("action without root: got %d, want 403", resp.StatusCode)
	}

	// 3. Start root mode.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"correct horse battery staple"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root start: got %d", resp.StatusCode)
	}

	// 4. start → 200, state changed, undo recorded.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"start"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start action: got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	after, _ := body["after"].(map[string]any)
	if after["active"] != true {
		t.Fatalf("after.active = %v, want true", after["active"])
	}
	if body["reversible"] != true || body["undo_id"] == "" || body["audit_id"] == "" {
		t.Fatalf("reversible/undo_id/audit_id = %v/%v/%v",
			body["reversible"], body["undo_id"], body["audit_id"])
	}

	// 5. Undo entry carries the inverse action.
	entries, _, err := store.ListUndoEntries(1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("undo entries = %d, want 1", len(entries))
	}
	if entries[0].Type != models.UndoServiceToggle ||
		entries[0].Metadata["inverse_action"] != "stop" {
		t.Fatalf("undo entry = %+v", entries[0])
	}

	// 6. Audit has SERVICE_START success (root mode) and the denied attempt.
	var sawSuccess, sawDenied bool
	for _, entry := range store.AllAuditLogs() {
		if entry.EventCode == models.EventServiceStart {
			if entry.Status == "success" && entry.RootMode {
				sawSuccess = true
			}
			if entry.Status == "denied" {
				sawDenied = true
			}
		}
	}
	if !sawSuccess || !sawDenied {
		t.Errorf("audit: success=%v denied=%v, want both true", sawSuccess, sawDenied)
	}

	// 7. Invalid unit / action → 400.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx; rm -rf /","action":"start"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid unit: got %d, want 400", resp.StatusCode)
	}
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"mask"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid action: got %d, want 400", resp.StatusCode)
	}

	// 8. stop + restart: audited but restart is NOT undoable (§10).
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"stop"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop action: got %d", resp.StatusCode)
	}
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"restart"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restart action: got %d", resp.StatusCode)
	}
	if body := readBody(t, resp); body["reversible"] != false || body["undo_id"] != "" {
		t.Fatalf("restart must be irreversible, got %v/%v",
			body["reversible"], body["undo_id"])
	}

	// 9. Ending root mode gates actions again.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/end", "",
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root end: got %d", resp.StatusCode)
	}
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"start"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("action after root end: got %d, want 403", resp.StatusCode)
	}
}

func TestServiceActionUndoRoundTrip(t *testing.T) {
	ts, setup, _, engine := newServiceTestEnv(t)
	session, csrf := completeSetup(t, ts, setup)

	// Elevate, start nginx, capture the undo id.
	resp := doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"correct horse battery staple"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root start: got %d", resp.StatusCode)
	}
	resp = doReq(t, http.MethodPost, ts.URL+"/api/services/action",
		`{"unit":"nginx.service","action":"start"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start: got %d", resp.StatusCode)
	}
	undoID, _ := readBody(t, resp)["undo_id"].(string)
	if undoID == "" {
		t.Fatal("expected undo id")
	}

	// Undo must run the reverser (stop) through the helper.
	if err := engine.Undo(undoID); err != nil {
		t.Fatalf("undo: %v", err)
	}

	// The service must be inactive again.
	resp = doReq(t, http.MethodGet, ts.URL+"/api/services", "",
		[]*http.Cookie{session}, "")
	list, _ := readBody(t, resp)["services"].([]any)
	unit, _ := list[0].(map[string]any)
	if unit["active"] != false {
		t.Fatalf("after undo active = %v, want false", unit["active"])
	}

	// Second undo is refused.
	if err := engine.Undo(undoID); err == nil {
		t.Fatal("second undo must fail")
	}
}

func TestServiceListHelperDown(t *testing.T) {
	// The default env has no helper attached → graceful 503.
	ts, setup, _ := newTestEnv(t)
	session, _ := completeSetup(t, ts, setup)

	resp := doReq(t, http.MethodGet, ts.URL+"/api/services", "",
		[]*http.Cookie{session}, "")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("list without helper: got %d, want 503", resp.StatusCode)
	}
}
