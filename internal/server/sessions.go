package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

type sessionInfo struct {
	ID             string    `json:"id"`
	IPAddress      string    `json:"ip_address"`
	UserAgent      string    `json:"user_agent"`
	CreatedAt      time.Time `json:"created_at"`
	LastActivityAt time.Time `json:"last_activity_at"`
	IsCurrent      bool      `json:"is_current"`
}

type revokeSessionReq struct {
	ID string `json:"id"`
}

// handleSessionList returns all active sessions for the authenticated user.
func (s *Server) handleSessionList(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	sessions, err := s.opts.Store.GetUserSessions(sess.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get sessions")
		return
	}

	var out []sessionInfo
	for _, se := range sessions {
		out = append(out, sessionInfo{
			ID:             se.ID,
			IPAddress:      se.IPAddress,
			UserAgent:      se.UserAgent,
			CreatedAt:      se.CreatedAt,
			LastActivityAt: se.LastActivityAt,
			IsCurrent:      se.Token == sess.Token,
		})
	}
	if out == nil {
		out = []sessionInfo{}
	}

	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

// handleSessionRevoke deletes a specific session belonging to the authenticated user.
func (s *Server) handleSessionRevoke(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req revokeSessionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ID == "" {
		writeError(w, http.StatusBadRequest, "session id is required")
		return
	}

	if req.ID == sess.ID {
		writeError(w, http.StatusBadRequest, "cannot revoke current session, use logout instead")
		return
	}

	if err := s.opts.Store.DeleteSessionByID(req.ID, sess.UserID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "session not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to revoke session")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    sess.UserID,
		EventCode: models.EventUserModify,
		Target:    "session:" + req.ID,
		Status:    "success",
		Params: map[string]string{
			"action":     "revoke_session",
			"session_id": req.ID,
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// handleSessionRevokeOthers deletes all sessions for the authenticated user except current.
func (s *Server) handleSessionRevokeOthers(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	count, err := s.opts.Store.DeleteOtherUserSessions(sess.UserID, sess.Token)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke other sessions")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    sess.UserID,
		EventCode: models.EventUserModify,
		Target:    "sessions:others",
		Status:    "success",
		Params: map[string]string{
			"action":  "revoke_others",
			"revoked": strconv.Itoa(count),
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "revoked": count})
}
