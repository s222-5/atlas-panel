package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// ---------------------------------------------------------------------------
// Root mode (design doc §7)
// ---------------------------------------------------------------------------

// rootStartRequest carries the sudo-like re-authentication credentials.
type rootStartRequest struct {
	Password string `json:"password"`
	TOTP     string `json:"totp,omitempty"`
	Duration any    `json:"duration,omitempty"`
}

func canUseRootMode(role models.Role) bool {
	return role == models.RoleSuperuser || role == models.RoleAdmin
}

// handleRootStart re-authenticates the current user and starts a time-bound
// root-mode session (design doc §7: every root operation requires a fresh
// password check, plus TOTP when the account has it enabled).
func (s *Server) handleRootStart(w http.ResponseWriter, r *http.Request) {
	if s.opts.Root == nil {
		writeError(w, http.StatusServiceUnavailable, "root mode unavailable")
		return
	}
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}
	if !canUseRootMode(user.Role) {
		writeError(w, http.StatusForbidden, "admin or superuser required")
		return
	}

	var req rootStartRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	key := clientIP(r) + "|root|" + strings.ToLower(user.Username)
	if allowed, retryAfter := s.limiter.allowed(key); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
		writeError(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}

	if !auth.VerifyPassword(req.Password, user.PasswordHash, user.Salt) {
		s.rootReauthFailure(w, r, key, user, "bad password")
		return
	}
	if user.TOTPEnabled && !auth.ValidateTOTP(user.TOTPSecret, req.TOTP) {
		s.rootReauthFailure(w, r, key, user, "bad totp")
		return
	}
	s.limiter.reset(key)

	var dur time.Duration
	switch v := req.Duration.(type) {
	case float64:
		if v > 0 {
			dur = time.Duration(v) * time.Second
		}
	case string:
		if s, err := strconv.Atoi(v); err == nil && s > 0 {
			dur = time.Duration(s) * time.Second
		}
	}

	rs, err := s.opts.Root.Activate(user.ID, sess.ID, dur)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start root mode")
		return
	}
	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		RootMode:  true,
		EventCode: models.EventRootModeStart,
		Target:    "root",
		Status:    "success",
		Params:    map[string]string{"expires_at": rs.ExpiresAt.Format(time.RFC3339)},
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"root_active":  true,
		"root_seconds": int(s.opts.Root.GetRemainingTime(user.ID).Seconds()),
	})
}

// handleRootEnd terminates root mode immediately (§7: "Şimdi bitir").
func (s *Server) handleRootEnd(w http.ResponseWriter, r *http.Request) {
	if s.opts.Root == nil {
		writeError(w, http.StatusServiceUnavailable, "root mode unavailable")
		return
	}
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}
	if err := s.opts.Root.Deactivate(sess.UserID); err != nil && !errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "could not end root mode")
		return
	}
	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventRootModeEnd,
		Target:    "root",
		Status:    "success",
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"root_active":  false,
		"root_seconds": 0,
	})
}

// rootReauthFailure records a failed root re-authentication attempt using
// the same lockout policy as login (5 failures / 15 minutes).
func (s *Server) rootReauthFailure(w http.ResponseWriter, r *http.Request, key string, user *models.User, reason string) {
	locked, retryAfter := s.limiter.fail(key)
	status := http.StatusUnauthorized
	if locked {
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	}
	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventRootModeStart,
		Target:    "root",
		Status:    "failure",
		Params:    map[string]string{"reason": reason},
	})
	writeError(w, status, "invalid credentials")
}
