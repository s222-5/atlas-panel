package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/models"
)

// ---------------------------------------------------------------------------
// Login / logout (design doc §8.1)
// ---------------------------------------------------------------------------

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	TOTP     string `json:"totp,omitempty"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	key := clientIP(r) + "|" + strings.ToLower(req.Username)

	if allowed, retryAfter := s.limiter.allowed(key); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
		writeError(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}

	user, err := s.opts.Store.GetUserByUsername(req.Username)
	if err != nil {
		// Equalize timing with a real password check.
		auth.VerifyPassword(req.Password, s.dummyHash, "")
		s.loginFailure(w, r, key, req.Username, "unknown user")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash, user.Salt) {
		s.loginFailure(w, r, key, req.Username, "bad password")
		return
	}
	// Rehash-on-login: transparently upgrade legacy PBKDF2 (or weaker/older
	// argon2id) hashes to the current argon2id parameters. A failure here
	// must not block the login — the old hash keeps verifying.
	if auth.NeedsRehash(user.PasswordHash) {
		if phc, err := auth.HashPasswordArgon2id(req.Password); err == nil {
			upgraded := *user
			upgraded.PasswordHash = phc
			upgraded.Salt = "" // PHC string embeds the salt
			upgraded.UpdatedAt = time.Now()
			if err := s.opts.Store.UpdateUser(upgraded); err == nil {
				user = &upgraded
			}
		}
	}
	if user.TOTPEnabled {
		if req.TOTP == "" {
			s.loginFailure(w, r, key, req.Username, "missing totp")
			return
		}
		if !auth.ValidateTOTP(user.TOTPSecret, req.TOTP) {
			s.loginFailure(w, r, key, req.Username, "bad totp")
			return
		}
	}

	s.limiter.reset(key)
	s.startSession(w, r, user)
	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUserLogin,
		Target:    user.Username,
		Status:    "success",
	})
	writeJSON(w, http.StatusOK, map[string]string{
		"username": user.Username,
		"role":     string(user.Role),
	})
}

// loginFailure records a failed attempt, audits it and answers generically.
func (s *Server) loginFailure(w http.ResponseWriter, r *http.Request, key, username, reason string) {
	locked, retryAfter := s.limiter.fail(key)
	status := http.StatusUnauthorized
	if locked {
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	}
	s.auditLog(r, audit.LogEntry{
		Username:  username,
		EventCode: models.EventUserLogin,
		Target:    username,
		Status:    "failure",
		Params:    map[string]string{"reason": reason},
	})
	writeError(w, status, "invalid credentials")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess != nil {
		_ = s.opts.Sessions.DestroySession(sess.Token)
		s.auditLog(r, audit.LogEntry{
			UserID:    sess.UserID,
			EventCode: models.EventUserLogout,
			Target:    sess.UserID,
			Status:    "success",
		})
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
}
