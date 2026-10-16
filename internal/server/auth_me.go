package server

import (
	"io/fs"
	"net/http"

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
		"username":     user.Username,
		"role":         string(user.Role),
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
