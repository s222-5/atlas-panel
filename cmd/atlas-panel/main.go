// Command atlas-panel is the single distributable for the Atlas server
// management panel (design doc §13).
//
// Modes:
//
//	atlas-panel          run the unprivileged panel process (HTTPS UI)
//	atlas-panel helper   run the root helper process (typed IPC requests)
//	atlas-panel version  print the version
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/server"
	"github.com/atlas-panel/atlas/internal/services"
	"github.com/atlas-panel/atlas/internal/undo"
	"github.com/atlas-panel/atlas/web"
)

const version = "0.1.0-dev"

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)

	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "":
		runPanel()
	case "helper":
		runHelper()
	case "version":
		fmt.Println("atlas-panel", version)
	default:
		fmt.Fprintf(os.Stderr, "atlas-panel: unknown command %q (want \"helper\" or \"version\")\n", cmd)
		os.Exit(2)
	}
}

// runPanel starts the HTTPS panel process.
func runPanel() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("panel: config: %v", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		log.Fatalf("panel: data dir: %v", err)
	}

	store, err := db.Init(cfg.DataDir)
	if err != nil {
		log.Fatalf("panel: db: %v", err)
	}

	setup := auth.NewSetupManager(store, cfg.DataDir)
	if !setup.IsSetupComplete() {
		if token, err := setup.GenerateSetupToken(); err == nil {
			fmt.Printf("\nAtlas first-run setup.\nOpen the panel and use this one-time token:\n\n    %s\n\n", token)
		} else {
			log.Printf("panel: setup token: %v", err)
		}
	}

	sessions := auth.NewSessionManager(store, cfg.SessionLifetime, cfg.InactivityTimeout)
	auditLogger := audit.NewLogger(store)
	rootMgr := rootmode.NewManager(store, cfg.RootModeDefaultDuration)

	blobStore, err := undo.NewBlobStore(filepath.Join(cfg.DataDir, "undo"))
	if err != nil {
		log.Fatalf("panel: undo store: %v", err)
	}
	undoEngine := undo.NewEngine(store, blobStore)
	undoEngine.SetRetention(cfg.UndoRetentionDays, cfg.UndoMaxSizeBytes)

	// IPC client for the root helper. The panel never talks to root directly;
	// it only sends signed typed requests (design doc §4).
	ipcKey, err := ipc.LoadOrCreateKey(filepath.Join(cfg.DataDir, "ipc.key"))
	if err != nil {
		log.Fatalf("panel: ipc key: %v", err)
	}
	ipcClient, err := ipc.NewClient(cfg.SocketPath, ipcKey)
	if err != nil {
		log.Fatalf("panel: ipc client: %v", err)
	}

	// Reversing a service toggle runs through the helper in root mode; the
	// calling endpoint is responsible for requiring an active root session.
	undoEngine.SetServiceReverser(func(ctx context.Context, unit, action string) error {
		var resp ipc.ServiceActionResponse
		return ipcClient.Call(ctx, ipc.RequestMeta{RootMode: true},
			ipc.TypeServiceAction,
			ipc.ServiceActionRequest{Unit: unit, Action: action}, &resp)
	})

	srv, err := server.New(server.Options{
		Cfg:      cfg,
		Store:    store,
		Sessions: sessions,
		Setup:    setup,
		Audit:    auditLogger,
		Root:     rootMgr,
		IPC:      ipcClient,
		Undo:     undoEngine,
		Static:   web.FS,
	})
	if err != nil {
		log.Fatalf("panel: server: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go maintenance(ctx, sessions, rootMgr, undoEngine)

	if err := srv.Run(ctx); err != nil {
		log.Fatalf("panel: %v", err)
	}
	log.Print("panel: shut down cleanly")
}

// maintenance runs periodic cleanup of expired sessions, root sessions and
// undo entries (design doc §7, §10).
func maintenance(ctx context.Context, sessions *auth.SessionManager,
	rootMgr *rootmode.Manager, undoEngine *undo.Engine) {

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := sessions.CleanupExpiredSessions(); err == nil && n > 0 {
				log.Printf("maintenance: removed %d expired session(s)", n)
			}
			if err := rootMgr.CleanupExpired(); err != nil {
				log.Printf("maintenance: root sessions: %v", err)
			}
			if n, freed, err := undoEngine.Cleanup(); err == nil && (n > 0 || freed > 0) {
				log.Printf("maintenance: undo cleanup removed %d entr(y/ies), freed %d bytes", n, freed)
			}
		}
	}
}

// runHelper starts the privileged helper process that listens on the Unix
// socket for signed typed requests from the panel.
func runHelper() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("helper: config: %v", err)
	}

	// The panel owns the data directory and creates the signing key first;
	// the helper only reads it. Never create the key here: a root-owned key
	// file would be unreadable for the unprivileged panel. If the panel has
	// not started yet, exit non-zero and let systemd retry.
	ipcKey, err := ipc.LoadKey(filepath.Join(cfg.DataDir, "ipc.key"))
	if err != nil {
		log.Fatalf("helper: ipc key: %v (the panel must create it first)", err)
	}

	srv, err := ipc.NewServer(cfg.SocketPath, ipcKey)
	if err != nil {
		log.Fatalf("helper: ipc server: %v", err)
	}

	srv.Register(ipc.TypePing, func(_ context.Context, _ *ipc.Request) (any, error) {
		return ipc.PingResponse{
			PID:     os.Getpid(),
			GOOS:    runtime.GOOS,
			GOARCH:  runtime.GOARCH,
			Version: version,
		}, nil
	})

	// Service management (design doc §8.4): typed systemctl operations only.
	services.Register(srv, services.NewManager(nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("helper: listening on %s (pid %d)", cfg.SocketPath, os.Getpid())
	if err := srv.ListenAndServe(ctx); err != nil {
		log.Fatalf("helper: %v", err)
	}
	log.Print("helper: shut down cleanly")
}
