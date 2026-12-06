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
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/server"
	"github.com/atlas-panel/atlas/internal/services"
	"github.com/atlas-panel/atlas/internal/system"
	"github.com/atlas-panel/atlas/internal/transfer"
	"github.com/atlas-panel/atlas/internal/undo"
	"github.com/atlas-panel/atlas/internal/workspace"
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
	case "workspace-file", "workspace-shell":
		conn, err := workspace.WorkerConnection()
		if err != nil {
			log.Fatal(err)
		}
		if cmd == "workspace-file" {
			err = workspace.ServeFile(conn)
		} else {
			err = workspace.ServeShell(conn)
		}
		conn.Close()
		if err != nil {
			log.Fatal(err)
		}
	case "rescue":
		if err := runRescue(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "atlas-panel rescue:", err)
			os.Exit(1)
		}
	case "version":
		fmt.Println("atlas-panel", version)
	default:
		fmt.Fprintf(os.Stderr, "atlas-panel: unknown command %q (want \"helper\", \"rescue\" or \"version\")\n", cmd)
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

	// Exclusive data-directory lock: refuses a second panel instance and
	// keeps the rescue CLI from writing files this process would later
	// overwrite from its in-memory state (design doc §13).
	lock, err := db.AcquireDataDirLock(cfg.DataDir)
	if err != nil {
		log.Fatalf("panel: %v", err)
	}
	defer lock.Close()

	store, err := db.Init(cfg.DataDir)
	if err != nil {
		log.Fatalf("panel: db: %v", err)
	}
	defer store.Close()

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

	fm, err := filemanager.New(cfg.FileRoots, filemanager.DefaultLimits())
	if err != nil {
		log.Fatalf("panel: file manager: %v", err)
	}

	// Resumable upload sessions (design doc §8.3). Staged bytes live in the
	// data directory, never inside the managed file roots.
	transferStore, err := transfer.NewStore(
		filepath.Join(cfg.DataDir, "uploads"), 24*time.Hour)
	if err != nil {
		log.Fatalf("panel: transfer store: %v", err)
	}

	var workspaces *workspace.Client
	if runtime.GOOS == "linux" {
		workspaces = workspace.NewClient(ipcClient)
		undoEngine.SetFileHistory(func(userID string) (undo.FileHistory, error) {
			if _, err := store.GetUserByID(userID); err != nil {
				return nil, err
			}
			account, err := workspaces.Ensure(context.Background(), userID)
			if err != nil {
				return nil, err
			}
			return workspaces.Files(context.Background(), userID, account), nil
		})
	}

	srv, err := server.New(server.Options{
		Cfg:        cfg,
		Store:      store,
		Sessions:   sessions,
		Setup:      setup,
		Audit:      auditLogger,
		Root:       rootMgr,
		IPC:        ipcClient,
		Undo:       undoEngine,
		Files:      fm,
		Workspaces: workspaces,
		Transfers:  transferStore,
		Static:     web.FS,
	})
	if err != nil {
		log.Fatalf("panel: server: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go maintenance(ctx, sessions, rootMgr, undoEngine, transferStore)

	if err := srv.Run(ctx); err != nil {
		log.Fatalf("panel: %v", err)
	}
	log.Print("panel: shut down cleanly")
}

// maintenance runs periodic cleanup of expired sessions, root sessions,
// undo entries and upload staging files (design doc §7, §10, §8.3).
func maintenance(ctx context.Context, sessions *auth.SessionManager,
	rootMgr *rootmode.Manager, undoEngine *undo.Engine,
	transfers *transfer.Store) {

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
			// Expired upload sessions and orphaned staging files (§8.3).
			// Without this the data directory grows with every abandoned
			// or completed transfer.
			if transfers != nil {
				if n := transfers.Cleanup(); n > 0 {
					log.Printf("maintenance: removed %d expired upload session(s)", n)
				}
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

	// System event reading (Stage 1): auditd, logins, sudo via typed IPC.
	system.RegisterHandlers(srv)
	workspace.RegisterHelper(srv)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("helper: listening on %s (pid %d)", cfg.SocketPath, os.Getpid())
	if err := srv.ListenAndServe(ctx); err != nil {
		log.Fatalf("helper: %v", err)
	}
	log.Print("helper: shut down cleanly")
}

// runRescue implements the console-recovery flow (design doc §4,
// "kurtarma konsolu"): reset the superuser password, TOTP and recovery
// codes using local shell access. It is meant to be run on the server
// console with the panel stopped — the data-directory lock makes a live
// panel a hard refusal.
func runRescue(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("rescue", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "skip the interactive RESET confirmation (for automation)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}

	// The store (JSON or SQLite, depending on era) must never overwrite
	// rescue's changes behind its back: rescue against a live panel would be
	// reverted by the panel's next write (revoked sessions return, the
	// RECOVERY_RESET entry vanishes, and the new password is never visible
	// to the panel). Hold the lock for the whole recovery; refuse while a
	// panel owns it.
	lock, err := db.AcquireDataDirLock(cfg.DataDir)
	if err != nil {
		if errors.Is(err, db.ErrDataLocked) {
			return fmt.Errorf("the panel is running — stop it first (systemctl stop atlas-panel), then run rescue again")
		}
		return fmt.Errorf("lock data dir: %w", err)
	}
	defer lock.Close()

	store, err := db.Init(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer store.Close()

	// Locate the superuser account.
	users, err := store.ListUsers()
	if err != nil {
		return fmt.Errorf("list users: %w", err)
	}
	var target *models.User
	for i := range users {
		if users[i].Role == models.RoleSuperuser {
			target = &users[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("no superuser account exists yet — run the web setup instead")
	}

	// Confirm the destructive action: interactive TTY + typed "RESET",
	// unless --yes was passed for automation.
	if !*yes {
		info, err := os.Stdin.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return fmt.Errorf("refusing interactive confirmation without a TTY (use --yes)")
		}
		fmt.Fprintf(os.Stderr,
			"This will reset superuser %q: new password, new recovery codes,\n"+
				"TOTP disabled, all sessions revoked. Stop the panel first.\n"+
				"Type RESET to continue: ", target.Username)
		var line string
		_, _ = fmt.Fscanln(os.Stdin, &line)
		if strings.TrimSpace(line) != "RESET" {
			return fmt.Errorf("confirmation not given, aborting")
		}
	}

	// One-time password — printed exactly once, never stored in plaintext.
	const pwLen = 24
	const pwCharset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	pw := make([]byte, pwLen)
	for i := range pw {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pwCharset))))
		if err != nil {
			return fmt.Errorf("generate password: %w", err)
		}
		pw[i] = pwCharset[n.Int64()]
	}

	hash, err := auth.HashPasswordArgon2id(string(pw))
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	codes, err := auth.GenerateRecoveryCodes(10)
	if err != nil {
		return fmt.Errorf("generate recovery codes: %w", err)
	}

	now := time.Now()
	target.PasswordHash = hash
	target.Salt = "" // argon2id PHC string embeds the salt
	target.TOTPEnabled = false
	target.TOTPSecret = ""
	target.RecoveryCodes = codes
	target.UpdatedAt = now
	if err := store.UpdateUser(*target); err != nil {
		return fmt.Errorf("update user: %w", err)
	}

	revoked, err := store.DeleteUserSessions(target.ID)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	if err := store.EndRootSession(target.ID); err != nil && err != db.ErrNotFound {
		return fmt.Errorf("end root session: %w", err)
	}

	// Tamper-evident record of the recovery reset.
	if _, err := audit.NewLogger(store).Log(audit.LogEntry{
		UserID:    target.ID,
		Username:  target.Username,
		EventCode: models.EventRecoveryReset,
		Target:    target.Username,
		Status:    "success",
		IPAddress: "local",
		Params:    map[string]string{"via": "cli"},
	}); err != nil {
		return fmt.Errorf("audit log: %w", err)
	}

	fmt.Fprintf(stdout, `
Superuser %q has been reset.
  Temporary password: %s
  Recovery codes (shown once, store them safely):
    %s
  TOTP: disabled
  Sessions revoked: %d
Sign in and change the password immediately.
`, target.Username, string(pw), strings.Join(codes, "\n    "), revoked)
	return nil
}
