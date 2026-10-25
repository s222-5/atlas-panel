package server

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"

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
	// Authenticate via session cookie or query token
	var token string
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		token = c.Value
	}
	if token == "" {
		token = r.URL.Query().Get("token")
	}

	if token == "" {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}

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

	// Spawn shell: root shell via sudo if isRoot is active, otherwise user shell
	var cmdArgs []string
	if isRoot {
		if os.Getuid() == 0 {
			cmdArgs = []string{"/bin/bash", "-l"}
		} else {
			cmdArgs = []string{"sudo", "-n", "-i"}
		}
	} else {
		cmdArgs = []string{"/bin/bash", "-l"}
	}

	ptySess, err := terminal.NewCommandSession(cmdArgs, nil, terminal.Winsize{Rows: 24, Cols: 80})
	if err != nil && isRoot && len(cmdArgs) > 0 && cmdArgs[0] == "sudo" {
		log.Printf("terminal: root sudo failed (%v), falling back to user shell", err)
		cmdArgs = []string{"/bin/bash", "-l"}
		ptySess, err = terminal.NewCommandSession(cmdArgs, nil, terminal.Winsize{Rows: 24, Cols: 80})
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

		// Raw terminal input
		if _, werr := ptySess.Write(payload); werr != nil {
			if werr == io.EOF {
				break
			}
		}
	}
}
