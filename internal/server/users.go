package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

var validUsername = regexp.MustCompile(`^[a-zA-Z0-9_\-\.]{3,32}$`)

type userSummary struct {
	ID          string      `json:"id"`
	Username    string      `json:"username"`
	Role        models.Role `json:"role"`
	TOTPEnabled bool        `json:"totp_enabled"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// requireSuperuser ensures the authenticated user is the single superuser.
func (s *Server) requireSuperuser(r *http.Request) (*models.User, bool) {
	sess := userFromContext(r)
	if sess == nil {
		return nil, false
	}
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil || user.Role != models.RoleSuperuser {
		return nil, false
	}
	return user, true
}

// handleUserList returns all accounts. Only the superuser may view them.
func (s *Server) handleUserList(w http.ResponseWriter, r *http.Request) {
	_, ok := s.requireSuperuser(r)
	if !ok {
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	users, err := s.opts.Store.ListUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}

	out := make([]userSummary, 0, len(users))
	for _, u := range users {
		out = append(out, userSummary{
			ID:          u.ID,
			Username:    u.Username,
			Role:        u.Role,
			TOTPEnabled: u.TOTPEnabled,
			CreatedAt:   u.CreatedAt,
			UpdatedAt:   u.UpdatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

type createUserReq struct {
	Username string      `json:"username"`
	Password string      `json:"password"`
	Role     models.Role `json:"role"`
}

// handleUserCreate provisions a new panel account (admin or user).
func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	currUser, ok := s.requireSuperuser(r)
	if !ok {
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	var req createUserReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if !validUsername.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "username must be 3-32 alphanumeric characters, dash, dot or underscore")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if req.Role != models.RoleAdmin && req.Role != models.RoleUser {
		writeError(w, http.StatusBadRequest, "role must be admin or user")
		return
	}

	hash, err := auth.HashPasswordArgon2id(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	now := time.Now().UTC()
	newUser := models.User{
		ID:           models.GenerateID(),
		Username:     req.Username,
		PasswordHash: hash,
		Role:         req.Role,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.opts.Store.CreateUser(newUser); err != nil {
		if errors.Is(err, db.ErrAlreadyExists) {
			writeError(w, http.StatusConflict, "username already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	s.provisionWorkspace(r.Context(), newUser.ID)

	s.auditLog(r, audit.LogEntry{
		UserID:    currUser.ID,
		Username:  currUser.Username,
		EventCode: models.EventUserCreate,
		Target:    newUser.Username,
		Status:    "success",
		Params: map[string]string{
			"created_user_id": newUser.ID,
			"role":            string(newUser.Role),
		},
	})

	writeJSON(w, http.StatusCreated, userSummary{
		ID:          newUser.ID,
		Username:    newUser.Username,
		Role:        newUser.Role,
		TOTPEnabled: false,
		CreatedAt:   newUser.CreatedAt,
		UpdatedAt:   newUser.UpdatedAt,
	})
}

type updateUserRoleReq struct {
	ID   string      `json:"id"`
	Role models.Role `json:"role"`
}

// handleUserRole updates an account's role (admin <-> user).
func (s *Server) handleUserRole(w http.ResponseWriter, r *http.Request) {
	currUser, ok := s.requireSuperuser(r)
	if !ok {
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	var req updateUserRoleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.ID == currUser.ID {
		writeError(w, http.StatusBadRequest, "cannot modify superuser role")
		return
	}
	if req.Role != models.RoleAdmin && req.Role != models.RoleUser {
		writeError(w, http.StatusBadRequest, "role must be admin or user")
		return
	}

	target, err := s.opts.Store.GetUserByID(req.ID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}
	if target.Role == models.RoleSuperuser {
		writeError(w, http.StatusBadRequest, "cannot modify superuser role")
		return
	}

	before := *target
	oldRole := target.Role
	target.Role = req.Role
	target.UpdatedAt = time.Now().UTC()

	if err := s.opts.Store.UpdateUserIfUnchanged(before, *target); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update role")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    currUser.ID,
		Username:  currUser.Username,
		EventCode: models.EventUserModify,
		Target:    target.Username,
		Status:    "success",
		Params: map[string]string{
			"target_id": target.ID,
			"old_role":  string(oldRole),
			"new_role":  string(target.Role),
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

type resetPasswordReq struct {
	ID       string `json:"id"`
	Password string `json:"password"`
}

// handleUserPassword resets an account's password and revokes its sessions.
func (s *Server) handleUserPassword(w http.ResponseWriter, r *http.Request) {
	currUser, ok := s.requireSuperuser(r)
	if !ok {
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	var req resetPasswordReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	target, err := s.opts.Store.GetUserByID(req.ID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}

	hash, err := auth.HashPasswordArgon2id(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	before := *target
	target.PasswordHash = hash
	target.Salt = ""
	target.UpdatedAt = time.Now().UTC()

	if err := s.opts.Store.UpdateUserIfUnchanged(before, *target); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update password")
		return
	}

	// Revoke active sessions for target user so old credentials cannot linger.
	_, _ = s.opts.Store.DeleteUserSessions(target.ID)

	s.auditLog(r, audit.LogEntry{
		UserID:    currUser.ID,
		Username:  currUser.Username,
		EventCode: models.EventUserModify,
		Target:    target.Username,
		Status:    "success",
		Params: map[string]string{
			"target_id": target.ID,
			"action":    "password_reset",
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

type deleteUserReq struct {
	ID string `json:"id"`
}

// handleUserDelete deletes a user account and purges its sessions.
func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	currUser, ok := s.requireSuperuser(r)
	if !ok {
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	var req deleteUserReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.ID == currUser.ID {
		writeError(w, http.StatusBadRequest, "cannot delete your own superuser account")
		return
	}

	target, err := s.opts.Store.GetUserByID(req.ID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}
	if target.Role == models.RoleSuperuser {
		writeError(w, http.StatusBadRequest, "cannot delete superuser")
		return
	}

	// Revoke sessions first.
	_, _ = s.opts.Store.DeleteUserSessions(target.ID)

	if err := s.opts.Store.DeleteUser(target.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    currUser.ID,
		Username:  currUser.Username,
		EventCode: models.EventUserDelete,
		Target:    target.Username,
		Status:    "success",
		Params: map[string]string{
			"deleted_user_id": target.ID,
			"role":            string(target.Role),
		},
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}
