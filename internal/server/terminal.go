package server

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/terminal"
)

type wsControlMessage struct {
	Type string `json:"type"`
	Rows uint16 `json:"rows"`
	Cols uint16 `json:"cols"`
}

// handleTerminalWS handles WebSocket connections for interactive PTY sessions (design doc §8.5).
func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	token := cookie.Value

	sess, err := s.opts.Sessions.ValidateSession(token)
	if err != nil {
		http.Error(w, "invalid or expired session", http.StatusUnauthorized)
		return
	}

	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		http.Error(w, "unknown user", http.StatusUnauthorized)
		return
	}

	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Scheme != "https" || !strings.EqualFold(origin.Host, r.Host) || origin.User != nil || origin.Path != "" {
		http.Error(w, "WebSocket origin denied", http.StatusForbidden)
		return
	}

	isRoot := false
	if s.opts.Root != nil {
		_, isRoot = s.opts.Root.IsActive(user.ID)
	}

	ws, err := terminal.Upgrade(w, r)
	if err != nil {
		log.Printf("terminal: ws upgrade error: %v", err)
		return
	}
	defer ws.Close()

	var ptySess interface {
		io.ReadWriteCloser
		Resize(terminal.Winsize) error
	}
	if s.opts.Workspaces != nil {
		if _, err = s.ensureWorkspace(r.Context(), user.ID); err == nil {
			ptySess, err = s.opts.Workspaces.OpenShell(r.Context(), user.ID, user.Username)
		}
	} else {
		ptySess, err = terminal.NewCommandSession([]string{"/bin/bash", "-l"}, nil, terminal.Winsize{Rows: 24, Cols: 80})
	}
	if err != nil {
		log.Printf("terminal: pty spawn error: %v", err)
		_ = ws.WriteMessage(terminal.OpcodeText, []byte("\r\n[Atlas Panel] Failed to spawn PTY: "+err.Error()+"\r\n"))
		return
	}
	defer ptySess.Close()

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		RootMode:  isRoot,
		EventCode: models.EventTerminalOpen,
		Target:    "pty",
		Status:    "success",
		Params: map[string]string{
			"root": func() string {
				if isRoot {
					return "true"
				}
				return "false"
			}(),
		},
	})

	defer func() {
		s.auditLog(r, audit.LogEntry{
			UserID:    user.ID,
			Username:  user.Username,
			RootMode:  isRoot,
			EventCode: models.EventTerminalClose,
			Target:    "pty",
			Status:    "success",
		})
	}()

	closed := make(chan struct{})
	defer close(closed)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-closed:
				return
			case <-ticker.C:
				current, err := s.opts.Store.GetSession(token)
				now := time.Now()
				if err != nil || !now.Before(current.ExpiresAt) ||
					(s.opts.Cfg.InactivityTimeout > 0 && now.Sub(current.LastActivityAt) > s.opts.Cfg.InactivityTimeout) {
					_ = ptySess.Close()
					_ = ws.Close()
					return
				}
			}
		}
	}()

	// Goroutine 1: PTY Output -> WebSocket Client
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptySess.Read(buf)
			if n > 0 {
				if werr := ws.WriteMessage(terminal.OpcodeBinary, buf[:n]); werr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		_ = ws.Close()
	}()

	// Goroutine 2 (Main loop): WebSocket Client -> PTY Input / Resize
	for {
		op, payload, err := ws.ReadMessage()
		if err != nil {
			break
		}

		if op == terminal.OpcodeClose {
			break
		}

		if len(payload) > 0 && payload[0] == '{' {
			var ctrl wsControlMessage
			if jerr := json.Unmarshal(payload, &ctrl); jerr == nil && ctrl.Type == "resize" {
				if ctrl.Rows > 0 && ctrl.Cols > 0 {
					_ = ptySess.Resize(terminal.Winsize{Rows: ctrl.Rows, Cols: ctrl.Cols})
				}
				continue
			}
		}

		// Record real terminal activity without allowing the idle monitor to
		// keep an unattended session alive indefinitely.
		if _, err := s.opts.Sessions.ValidateSession(token); err != nil {
			break
		}

		// Raw terminal input
		if _, werr := ptySess.Write(payload); werr != nil {
			if werr == io.EOF {
				break
			}
		}
	}
}
