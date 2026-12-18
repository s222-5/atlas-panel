// Command fixture serves the embedded Atlas UI and real HTTP handlers against
// disposable data. Its service runner is entirely in memory.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/server"
	"github.com/atlas-panel/atlas/internal/services"
	"github.com/atlas-panel/atlas/internal/transfer"
	"github.com/atlas-panel/atlas/internal/undo"
	"github.com/atlas-panel/atlas/web"
)

func main() {
	if len(os.Args) != 3 || (os.Args[2] != "fake" && os.Args[2] != "unavailable") {
		log.Fatal("usage: fixture TEMP_DIRECTORY fake|unavailable")
	}
	if err := run(os.Args[1], os.Args[2] == "fake"); err != nil {
		log.Fatal(err)
	}
}

func run(dir string, withHelper bool) error {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	// The parent owns stdin. EOF also tears down the server if the worker dies.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()

	cfg := config.DefaultConfig()
	cfg.DataDir = filepath.Join(dir, "data")
	cfg.SocketPath = filepath.Join(dir, "helper.sock")
	filesDir := filepath.Join(dir, "files")
	for _, path := range []string{cfg.DataDir, filesDir, filepath.Join(filesDir, "source"), filepath.Join(filesDir, "destination")} {
		if err := os.Mkdir(path, 0700); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(filesDir, "source", "sample.txt"), []byte("Atlas fixture\n"), 0600); err != nil {
		return err
	}
	store, err := db.Init(cfg.DataDir)
	if err != nil {
		return err
	}
	defer store.Close()
	setup := auth.NewSetupManager(store, cfg.DataDir)
	token, err := setup.GenerateSetupToken()
	if err != nil {
		return err
	}
	files, err := filemanager.New([]string{filesDir}, filemanager.DefaultLimits())
	if err != nil {
		return err
	}
	transfers, err := transfer.NewStore(filepath.Join(cfg.DataDir, "uploads"), 24*time.Hour)
	if err != nil {
		return err
	}
	blobs, err := undo.NewBlobStore(filepath.Join(cfg.DataDir, "undo"))
	if err != nil {
		return err
	}
	key, err := ipc.LoadOrCreateKey(filepath.Join(cfg.DataDir, "ipc.key"))
	if err != nil {
		return err
	}
	client, err := ipc.NewClient(cfg.SocketPath, key)
	if err != nil {
		return err
	}

	engine := undo.NewEngine(store, blobs)
	engine.SetRetention(cfg.UndoRetentionDays, cfg.UndoMaxSizeBytes)
	engine.SetServiceReverser(func(ctx context.Context, unit, action string) error {
		var response ipc.ServiceActionResponse
		return client.Call(ctx, ipc.RequestMeta{RootMode: true}, ipc.TypeServiceAction,
			ipc.ServiceActionRequest{Unit: unit, Action: action}, &response)
	})
	if withHelper {
		stop, err := startHelper(ctx, cfg.SocketPath, key)
		if err != nil {
			return err
		}
		defer stop()
	}

	panel, err := server.New(server.Options{
		Cfg: cfg, Store: store, Setup: setup, Audit: audit.NewLogger(store),
		Sessions: auth.NewSessionManager(store, cfg.SessionLifetime, cfg.InactivityTimeout),
		Root:     rootmode.NewManager(store, cfg.RootModeDefaultDuration),
		IPC:      client, Undo: engine, Files: files, Transfers: transfers, Static: web.FS,
	})
	if err != nil {
		return err
	}
	handler := panel.Handler()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	httpServer := &httptest.Server{
		Listener: listener,
		Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Browser terminal lifecycle tests use an intercepted WebSocket.
			// Never let an upgrade launch a host login shell in this fixture.
			if r.URL.Path == "/api/terminal/ws" && strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				http.Error(w, "PTY disabled in E2E fixture", http.StatusNotImplemented)
				return
			}
			handler.ServeHTTP(w, r)
		})},
	}
	httpServer.StartTLS()
	defer httpServer.Close()

	if err := json.NewEncoder(os.Stdout).Encode(map[string]string{
		"url": httpServer.URL, "token": token, "files": filesDir,
	}); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

func startHelper(parent context.Context, path string, key []byte) (func(), error) {
	helper, err := ipc.NewServer(path, key)
	if err != nil {
		return nil, err
	}
	services.Register(helper, services.NewManager((&fakeService{}).run))
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	var listenErr error
	go func() {
		listenErr = helper.ListenAndServe(ctx)
		close(done)
	}()
	stop := func() {
		cancel()
		<-done
	}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			cancel()
			return nil, fmt.Errorf("fixture helper exited: %v", listenErr)
		case <-ctx.Done():
			stop()
			return nil, ctx.Err()
		case <-deadline.C:
			stop()
			return nil, errors.New("fixture helper did not become ready")
		case <-ticker.C:
			conn, err := net.DialTimeout("unix", path, 100*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				return stop, nil
			}
		}
	}
}

const fixtureUnit = "atlas-fixture.service"

type fakeService struct {
	mu      sync.Mutex
	active  bool
	enabled bool
}

func (f *fakeService) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name != "systemctl" || len(args) == 0 {
		return nil, fmt.Errorf("unexpected fixture runner request: %q %q", name, args)
	}
	state, sub := "inactive", "dead"
	if f.active {
		state, sub = "active", "running"
	}
	fileState := "disabled"
	if f.enabled {
		fileState = "enabled"
	}
	switch args[0] {
	case "list-units":
		return fmt.Appendf(nil, "%s loaded %s %s Atlas Fixture Service\n", fixtureUnit, state, sub), nil
	case "list-unit-files":
		return fmt.Appendf(nil, "%s %s enabled\n", fixtureUnit, fileState), nil
	}
	if len(args) < 2 || args[1] != fixtureUnit {
		return nil, fmt.Errorf("unexpected fixture runner unit: %q", args)
	}
	switch args[0] {
	case "show":
		return fmt.Appendf(nil, "Id=%s\nDescription=Atlas Fixture Service\nLoadState=loaded\nActiveState=%s\nSubState=%s\nUnitFileState=%s\n", fixtureUnit, state, sub, fileState), nil
	case "start", "restart":
		f.active = true
		return nil, nil
	case "stop":
		f.active = false
		return nil, nil
	case "enable":
		f.enabled = true
		return nil, nil
	case "disable":
		f.enabled = false
		return nil, nil
	default:
		return nil, fmt.Errorf("unsupported fixture runner action: %q", args[0])
	}
}
