package server

import (
	"net/http"
	"strings"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/models"
)

// minPasswordLen is the required superuser/login password length.
const minPasswordLen = 12

// ---------------------------------------------------------------------------
// Setup — one-time superuser creation (design doc §6)
// ---------------------------------------------------------------------------

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"needed": !s.opts.Setup.IsSetupComplete()})
}

type setupRequest struct {
	Token    string `json:"token"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.opts.Setup.IsSetupComplete() {
		writeError(w, http.StatusConflict, "setup already completed")
		return
	}
	var req setupRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Password) < minPasswordLen {
		writeError(w, http.StatusBadRequest,
			"username must be at least 3 and password at least 12 characters")
		return
	}
	if !s.opts.Setup.ValidateSetupToken(req.Token) {
		s.auditLog(r, audit.LogEntry{
			Username:  req.Username,
			EventCode: models.EventUserCreate,
			Target:    req.Username,
			Status:    "denied",
		})
		writeError(w, http.StatusForbidden, "invalid setup token")
		return
	}

	user, err := s.opts.Setup.CreateSuperuser(req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusConflict, "could not create superuser")
		return
	}

	s.provisionWorkspace(r.Context(), user.ID)

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUserCreate,
		Target:    user.Username,
		Status:    "success",
	})

	s.startSession(w, r, user)
	writeJSON(w, http.StatusCreated, map[string]string{
		"username": user.Username,
		"role":     string(user.Role),
	})
}
