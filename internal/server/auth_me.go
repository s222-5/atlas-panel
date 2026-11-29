package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/models"
)

// ---------------------------------------------------------------------------
// Identity
// ---------------------------------------------------------------------------

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}

	resp := map[string]any{
		"id":           user.ID,
		"username":     user.Username,
		"role":         string(user.Role),
		"totp_enabled": user.TOTPEnabled,
		"created_at":   user.CreatedAt,
		"updated_at":   user.UpdatedAt,
		"root_active":  false,
		"root_seconds": 0,
	}
	if s.opts.Root != nil {
		if _, active := s.opts.Root.IsActive(user.ID); active {
			resp["root_active"] = true
			resp["root_seconds"] = int(s.opts.Root.GetRemainingTime(user.ID).Seconds())
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type changePasswordReq struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) handleMePassword(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req changePasswordReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not found")
		return
	}

	if !auth.VerifyPassword(req.CurrentPassword, user.PasswordHash, user.Salt) {
		writeError(w, http.StatusForbidden, "current password does not match")
		return
	}

	hash, err := auth.HashPasswordArgon2id(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	user.PasswordHash = hash
	user.Salt = ""
	user.UpdatedAt = time.Now().UTC()

	if err := s.opts.Store.UpdateUser(*user); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update password")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUserModify,
		Target:    user.Username,
		Status:    "success",
		Params: map[string]string{
			"action": "change_password",
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleMeTOTPSetup(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not found")
		return
	}

	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate totp secret")
		return
	}
	uri := auth.GenerateTOTPURI(secret, user.Username, "Atlas")
	codes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate recovery codes")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"secret":         secret,
		"uri":            uri,
		"recovery_codes": codes,
	})
}

type enableTOTPReq struct {
	Secret        string   `json:"secret"`
	Code          string   `json:"code"`
	RecoveryCodes []string `json:"recovery_codes"`
}

func (s *Server) handleMeTOTPEnable(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req enableTOTPReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !auth.ValidateTOTP(req.Secret, req.Code) {
		writeError(w, http.StatusBadRequest, "invalid verification code")
		return
	}

	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not found")
		return
	}

	user.TOTPSecret = req.Secret
	user.TOTPEnabled = true
	if len(req.RecoveryCodes) > 0 {
		user.RecoveryCodes = req.RecoveryCodes
	}
	user.UpdatedAt = time.Now().UTC()

	if err := s.opts.Store.UpdateUser(*user); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to enable totp")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUserModify,
		Target:    user.Username,
		Status:    "success",
		Params: map[string]string{
			"action": "enable_totp",
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

type disableTOTPReq struct {
	Password string `json:"password"`
}

func (s *Server) handleMeTOTPDisable(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req disableTOTPReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not found")
		return
	}

	if !auth.VerifyPassword(req.Password, user.PasswordHash, user.Salt) {
		writeError(w, http.StatusForbidden, "password does not match")
		return
	}

	user.TOTPSecret = ""
	user.TOTPEnabled = false
	user.RecoveryCodes = nil
	user.UpdatedAt = time.Now().UTC()

	if err := s.opts.Store.UpdateUser(*user); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to disable totp")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUserModify,
		Target:    user.Username,
		Status:    "success",
		Params: map[string]string{
			"action": "disable_totp",
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleMeTOTPCodes(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not found")
		return
	}

	codes := user.RecoveryCodes
	if codes == nil {
		codes = []string{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"totp_enabled":   user.TOTPEnabled,
		"recovery_codes": codes,
	})
}

// handleIndex serves the SPA shell.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(s.opts.Static, "index.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ui not available")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// ---------------------------------------------------------------------------
// Session cookie helpers
// ---------------------------------------------------------------------------

// startSession creates an authenticated session and sets its cookies.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user *models.User) {
	sess, err := s.opts.Sessions.CreateSession(user.ID, clientIP(r), r.UserAgent())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sess.Token,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(s.opts.Cfg.SessionLifetime.Seconds()),
	})
	// Rotate the CSRF token on privilege change.
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookie,
		Value:    newCSRFToken(),
		Path:     "/",
		Secure:   true,
		HttpOnly: false,
		SameSite: http.SameSiteStrictMode,
	})
}

// clearSessionCookie removes the session cookie.
func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}
