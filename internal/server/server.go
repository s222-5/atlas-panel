// Package server implements the unprivileged panel process: HTTPS serving,
// authentication endpoints, session/CSRF middleware and static UI delivery
// (design doc §4, panel process).
package server

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/readiness"
	"github.com/atlas-panel/atlas/internal/rootmode"
	"github.com/atlas-panel/atlas/internal/sysinfo"
	"github.com/atlas-panel/atlas/internal/transfer"
	"github.com/atlas-panel/atlas/internal/undo"
	"github.com/atlas-panel/atlas/internal/workspace"
)

// Cookie names.
const (
	sessionCookie = "atlas_session"
	csrfCookie    = "atlas_csrf"
	csrfHeader    = "X-CSRF-Token"
)

// maxJSONBody caps request bodies on API endpoints.
const maxJSONBody = 64 << 10 // 64 KiB

// Options configures the panel server. The first five fields are required;
// Root, IPC, Undo, Transfers and Static are optional and degrade gracefully
// when nil.
type Options struct {
	Cfg        *config.Config
	Store      *db.Store
	Sessions   *auth.SessionManager
	Setup      *auth.SetupManager
	Audit      *audit.Logger
	Root       *rootmode.Manager
	IPC        *ipc.Client
	Undo       *undo.Engine
	Files      *filemanager.Manager
	Workspaces *workspace.Client
	Transfers  *transfer.Store
	Static     fs.FS
}

// Server is the panel HTTP(S) server.
type Server struct {
	undoRequests sync.Mutex
	opts         Options
	mux          *http.ServeMux
	limiter      *loginLimiter

	// sysinfo is a persistent collector reused across metric polls so that
	// CPU percent and network rates can be derived from two samples.
	sysinfo *sysinfo.Collector

	// dummyHash lets us run the full password KDF for unknown users so
	// response timing does not reveal whether an account exists.
	dummyHash string
}

// New builds the server and all its routes.
func New(opts Options) (*Server, error) {
	if opts.Cfg == nil || opts.Store == nil || opts.Sessions == nil ||
		opts.Setup == nil || opts.Audit == nil {
		return nil, errors.New("server: required options missing")
	}

	dummyHash, err := auth.HashPasswordArgon2id("timing-equalizer-not-a-real-password")
	if err != nil {
		return nil, err
	}

	s := &Server{
		opts:      opts,
		limiter:   newLoginLimiter(5, 15*time.Minute, 15*time.Minute),
		dummyHash: dummyHash,
	}
	s.sysinfo = sysinfo.NewCollector(opts.Cfg.DataDir)
	s.routes()
	return s, nil
}

// routes registers every endpoint on the internal mux.
func (s *Server) routes() {
	mux := http.NewServeMux()
	s.mux = mux

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	// Setup (first run).
	mux.HandleFunc("GET /api/setup/status", s.handleSetupStatus)
	mux.Handle("POST /api/setup", s.csrf(http.HandlerFunc(s.handleSetup)))

	// Login / logout / identity.
	mux.Handle("POST /api/login", s.csrf(http.HandlerFunc(s.handleLogin)))
	mux.Handle("POST /api/logout", s.withAuth(s.csrf(http.HandlerFunc(s.handleLogout))))
	mux.Handle("GET /api/me", s.withAuth(http.HandlerFunc(s.handleMe)))

	// Root mode (design doc §7): sudo-like re-authentication.
	mux.Handle("POST /api/root/start", s.withAuth(s.csrf(http.HandlerFunc(s.handleRootStart))))
	mux.Handle("POST /api/root/end", s.withAuth(s.csrf(http.HandlerFunc(s.handleRootEnd))))

	// Identity & Users (design doc §6, §8.1).
	mux.Handle("GET /api/users", s.withAuth(http.HandlerFunc(s.handleUserList)))
	mux.Handle("POST /api/users", s.withAuth(s.csrf(http.HandlerFunc(s.handleUserCreate))))
	mux.Handle("POST /api/users/role", s.withAuth(s.csrf(http.HandlerFunc(s.handleUserRole))))
	mux.Handle("POST /api/users/password", s.withAuth(s.csrf(http.HandlerFunc(s.handleUserPassword))))
	mux.Handle("POST /api/users/delete", s.withAuth(s.csrf(http.HandlerFunc(s.handleUserDelete))))

	// Identity & access (design doc §8.1, §8.2).
	mux.Handle("POST /api/me/password", s.withAuth(s.csrf(http.HandlerFunc(s.handleMePassword))))
	mux.Handle("GET /api/me/totp/setup", s.withAuth(http.HandlerFunc(s.handleMeTOTPSetup)))
	mux.Handle("POST /api/me/totp/enable", s.withAuth(s.csrf(http.HandlerFunc(s.handleMeTOTPEnable))))
	mux.Handle("POST /api/me/totp/disable", s.withAuth(s.csrf(http.HandlerFunc(s.handleMeTOTPDisable))))
	mux.Handle("GET /api/me/totp/codes", s.withAuth(http.HandlerFunc(s.handleMeTOTPCodes)))
	mux.Handle("POST /api/me/totp/codes", s.withAuth(s.csrf(http.HandlerFunc(s.handleMeRotateTOTPCodes))))

	// Terminal (design doc §8.5): interactive PTY WebSocket.
	mux.HandleFunc("GET /api/terminal/ws", s.handleTerminalWS)

	// Services (design doc §8.4).
	mux.Handle("GET /api/services", s.withAuth(http.HandlerFunc(s.handleServiceList)))
	mux.Handle("POST /api/services/action", s.withAuth(s.csrf(http.HandlerFunc(s.handleServiceAction))))

	// Sessions (design doc §8.1).
	mux.Handle("GET /api/sessions", s.withAuth(http.HandlerFunc(s.handleSessionList)))
	mux.Handle("POST /api/sessions/revoke", s.withAuth(s.csrf(http.HandlerFunc(s.handleSessionRevoke))))
	mux.Handle("POST /api/sessions/revoke_others", s.withAuth(s.csrf(http.HandlerFunc(s.handleSessionRevokeOthers))))

	// System metrics & events (design doc §8.4, Stage 1).
	mux.Handle("GET /api/system/metrics", s.withAuth(http.HandlerFunc(s.handleSystemMetrics)))
	mux.Handle("GET /api/system-events", s.withAuth(http.HandlerFunc(s.handleSystemEvents)))

	// Audit & undo/redo (design doc §17, §18, Stage 3).
	mux.Handle("GET /api/audit", s.withAuth(http.HandlerFunc(s.handleAuditList)))
	mux.Handle("GET /api/audit/chain-export", s.withAuth(http.HandlerFunc(s.handleAuditChainExport)))
	mux.Handle("POST /api/undo/preview", s.withAuth(s.csrf(http.HandlerFunc(s.handleUndoPreview))))
	mux.Handle("POST /api/undo", s.withAuth(s.csrf(http.HandlerFunc(s.handleUndoExecute))))
	mux.Handle("POST /api/redo", s.withAuth(s.csrf(http.HandlerFunc(s.handleRedoExecute))))
	mux.Handle("GET /api/undo/requests", s.withAuth(http.HandlerFunc(s.handleUndoRequests)))
	mux.Handle("POST /api/undo/request", s.withAuth(s.csrf(http.HandlerFunc(s.handleUndoRequest))))
	mux.Handle("POST /api/undo/cancel", s.withAuth(s.csrf(http.HandlerFunc(s.handleUndoCancel))))
	mux.Handle("POST /api/undo/approve", s.withAuth(s.csrf(http.HandlerFunc(s.handleUndoApprove))))
	mux.Handle("POST /api/undo/reject", s.withAuth(s.csrf(http.HandlerFunc(s.handleUndoReject))))

	// Files (design doc §8.2/§8.3) — reads and mutations.
	mux.Handle("GET /api/files/list", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileList))))
	mux.Handle("GET /api/files/stat", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileStat))))
	mux.Handle("GET /api/files/tree", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileTree))))
	mux.Handle("GET /api/files/trash", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleTrashList))))
	mux.Handle("POST /api/files/trash", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleTrashMove)))))
	mux.Handle("POST /api/files/trash/restore",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleTrashRestore)))))
	mux.Handle("POST /api/files/trash/empty",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleTrashEmpty)))))
	mux.Handle("GET /api/files/read", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileRead))))
	mux.Handle("GET /api/files/preview", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFilePreview))))
	mux.Handle("GET /api/files/search", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileSearch))))
	mux.Handle("GET /api/files/download", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileDownload))))
	mux.Handle("GET /api/files/archive", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleArchiveList))))
	mux.Handle("POST /api/files/write", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileWrite)))))
	mux.Handle("POST /api/files/mkdir", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileMkdir)))))
	mux.Handle("POST /api/files/rename", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileRenamePath)))))
	mux.Handle("POST /api/files/move", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileMove)))))
	mux.Handle("POST /api/files/copy", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileCopy)))))
	mux.Handle("POST /api/files/delete", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileDelete)))))
	mux.Handle("POST /api/files/chmod", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileChmod)))))
	mux.Handle("POST /api/files/chown", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileChown)))))
	mux.Handle("POST /api/files/upload", s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleFileUpload)))))
	mux.Handle("POST /api/files/archive/extract",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleArchiveExtract)))))
	mux.Handle("POST /api/files/archive/create",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleArchiveCreate)))))

	// Resumable transfers (design doc §8.3).
	mux.Handle("GET /api/files/stream", s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFileStream))))

	mux.Handle("POST /api/files/upload/init",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleUploadInit)))))
	mux.Handle("POST /api/files/upload/chunk",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleUploadChunk)))))
	mux.Handle("GET /api/files/upload/status",
		s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleUploadStatus))))
	mux.Handle("POST /api/files/upload/complete",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleUploadComplete)))))
	mux.Handle("POST /api/files/upload/cancel",
		s.withAuth(s.csrf(s.withFileIdentity(http.HandlerFunc(s.handleUploadCancel)))))
	mux.Handle("GET /api/files/download/folder",
		s.withAuth(s.withFileIdentity(http.HandlerFunc(s.handleFolderDownload))))

	// Static UI (embedded).
	if s.opts.Static != nil {
		mux.HandleFunc("GET /{$}", s.handleIndex)
		for _, dir := range []string{"css", "js", "locales", "vendor"} {
			prefix := "/" + dir + "/"
			sub, err := fs.Sub(s.opts.Static, dir)
			if err != nil {
				continue
			}
			mux.Handle("GET "+prefix+"{path...}",
				http.StripPrefix(prefix, http.FileServer(http.FS(sub))))
		}
	}
}

// Handler returns the full middleware-wrapped handler.
func (s *Server) Handler() http.Handler {
	return s.secureHeaders(s.ensureCSRF(s.mux))
}

// auditLog writes an audit entry, logging (but not propagating) failures.
func (s *Server) auditLog(r *http.Request, ev audit.LogEntry) {
	ev.IPAddress = clientIP(r)
	if _, err := s.opts.Audit.Log(ev); err != nil {
		log.Printf("server: audit write failed (%s): %v", ev.EventCode, err)
	}
}

// userFromContext returns the authenticated session stored by withAuth.
func userFromContext(r *http.Request) *models.Session {
	sess, _ := r.Context().Value(sessionCtxKey{}).(*models.Session)
	return sess
}

type sessionCtxKey struct{}

// handleSystemMetrics reports the current system sample. The collector is
// persistent so CPU percent and network rates are derived across polls.
func (s *Server) handleSystemMetrics(w http.ResponseWriter, r *http.Request) {
	sample := s.sysinfo.Collect()
	writeJSON(w, http.StatusOK, sample)
}

// Run serves HTTPS until ctx is cancelled, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	cert, key, err := ensureTLS(s.opts.Cfg.TLSCertFile, s.opts.Cfg.TLSKeyFile, s.opts.Cfg.DataDir)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              s.opts.Cfg.ListenAddr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ln, err := net.Listen("tcp", s.opts.Cfg.ListenAddr)
	if err != nil {
		return err
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ServeTLS(&readiness.Listener{Listener: ln}, cert, key)
	}()
	log.Printf("panel: listening on https://%s", displayAddr(s.opts.Cfg.ListenAddr))

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		<-errCh
		return nil
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
