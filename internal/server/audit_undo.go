package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/undo"
)

// ---------------------------------------------------------------------------
// Audit log & undo/redo endpoints (design doc §17, §18) — API only, no UI.
// ---------------------------------------------------------------------------

// maxAuditPageSize caps the page_size query parameter.
const maxAuditPageSize = 200

type undoRequest struct {
	AuditLogID string `json:"audit_log_id"`
	Cascade    bool   `json:"cascade,omitempty"`
	Force      bool   `json:"force,omitempty"`
}

// handleAuditList returns a filtered, paginated audit log. Superusers see
// every entry; regular users only their own (§17).
func (s *Server) handleAuditList(w http.ResponseWriter, r *http.Request) {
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

	q := r.URL.Query()
	f := audit.QueryFilter{
		UserID:       q.Get("user_id"),
		EventCode:    q.Get("event_code"),
		SearchTarget: q.Get("search"),
	}
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.PageSize, _ = strconv.Atoi(q.Get("page_size"))
	if f.PageSize > maxAuditPageSize {
		f.PageSize = maxAuditPageSize
	}
	if q.Get("root") == "true" {
		f.RootModeOnly = true
	}
	if v := q.Get("start"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid start time (want RFC3339)")
			return
		}
		f.StartTime = &t
	}
	if v := q.Get("end"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid end time (want RFC3339)")
			return
		}
		f.EndTime = &t
	}

	// Non-superusers are restricted to their own trail.
	if user.Role != models.RoleSuperuser {
		f.UserID = user.ID
	}

	result, err := audit.NewQueryService(s.opts.Store).Query(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "audit query failed")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// actorFor resolves the acting identity from the session.
func (s *Server) actorFor(sess *models.Session) (undo.Actor, *models.User, error) {
	user, err := s.opts.Store.GetUserByID(sess.UserID)
	if err != nil {
		return undo.Actor{}, nil, err
	}
	return undo.Actor{
		UserID:      user.ID,
		Username:    user.Username,
		IsSuperuser: user.Role == models.RoleSuperuser,
	}, user, nil
}

// requireUndoEngine gates undo endpoints on the engine being wired up.
func (s *Server) requireUndoEngine(w http.ResponseWriter) bool {
	if s.opts.Undo == nil {
		writeError(w, http.StatusServiceUnavailable, "undo engine unavailable")
		return false
	}
	return true
}

func (s *Server) handleUndoPreview(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	actor, _, err := s.actorFor(sess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}
	if !s.requireUndoEngine(w) {
		return
	}

	var req undoRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AuditLogID == "" {
		writeError(w, http.StatusBadRequest, "audit_log_id required")
		return
	}

	item, err := s.opts.Undo.PreviewByAuditLog(actor, req.AuditLogID)
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "undo entry not found")
	case errors.Is(err, undo.ErrForbidden):
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventUndoExecute,
			Target:    req.AuditLogID,
			Status:    "denied",
			Params:    map[string]string{"reason": "not owner"},
		})
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "preview failed")
	default:
		writeJSON(w, http.StatusOK, item)
	}
}

// ensureRootForUndo enforces the root-mode gate for operations that reverse
// a state change made in root mode (service toggles, §7/§10).
func (s *Server) ensureRootForUndo(w http.ResponseWriter, r *http.Request,
	sess *models.Session, actor undo.Actor, auditLogID string) bool {

	entry, err := s.opts.Store.GetUndoEntryByAuditLog(auditLogID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "undo entry not found")
		return false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "undo lookup failed")
		return false
	}
	if entry.Type != models.UndoServiceToggle {
		return true
	}
	active := false
	if s.opts.Root != nil {
		_, active = s.opts.Root.IsActive(sess.UserID)
	}
	if !active {
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventUndoExecute,
			Target:    auditLogID,
			Status:    "denied",
			Params:    map[string]string{"reason": "root mode required"},
		})
		writeError(w, http.StatusForbidden, "root mode required")
		return false
	}
	return true
}

func (s *Server) handleUndoExecute(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	actor, _, err := s.actorFor(sess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}
	if !s.requireUndoEngine(w) {
		return
	}

	var req undoRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AuditLogID == "" {
		writeError(w, http.StatusBadRequest, "audit_log_id required")
		return
	}
	if !s.ensureRootForUndo(w, r, sess, actor, req.AuditLogID) {
		return
	}

	strategy := undo.ResolutionCancel
	if req.Force {
		strategy = undo.ResolutionForce
	} else if req.Cascade {
		strategy = undo.ResolutionCascade
	}

	undoneIDs, err := s.opts.Undo.UndoByAuditLog(actor, req.AuditLogID, strategy)
	var ce *undo.ConflictError
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "undo entry not found")
	case errors.Is(err, undo.ErrForbidden):
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventUndoExecute,
			Target:    req.AuditLogID,
			Status:    "denied",
			Params:    map[string]string{"reason": "not owner"},
		})
		writeError(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, undo.ErrAlreadyUndone):
		writeError(w, http.StatusConflict, "entry already undone")
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":    ce.Error(),
			"conflict": ce.Conflict,
		})
	case err != nil:
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventUndoExecute,
			Target:    req.AuditLogID,
			Status:    "failure",
			Params:    map[string]string{"error": err.Error()},
		})
		writeError(w, http.StatusInternalServerError, "undo failed")
	default:
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventUndoExecute,
			Target:    req.AuditLogID,
			Status:    "success",
			Params: map[string]string{
				"strategy":  string(strategy),
				"undone":    strconv.Itoa(len(undoneIDs)),
				"entry_ids": joinIDs(undoneIDs),
				"audit_ref": req.AuditLogID,
			},
		})
		writeJSON(w, http.StatusOK, map[string]any{"undone_ids": undoneIDs})
	}
}

func (s *Server) handleRedoExecute(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	actor, _, err := s.actorFor(sess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}
	if !s.requireUndoEngine(w) {
		return
	}

	var req undoRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AuditLogID == "" {
		writeError(w, http.StatusBadRequest, "audit_log_id required")
		return
	}
	if !s.ensureRootForUndo(w, r, sess, actor, req.AuditLogID) {
		return
	}

	entryID, err := s.opts.Undo.Redo(r.Context(), actor, req.AuditLogID)
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "undo entry not found")
	case errors.Is(err, undo.ErrForbidden):
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventRedoExecute,
			Target:    req.AuditLogID,
			Status:    "denied",
			Params:    map[string]string{"reason": "not owner"},
		})
		writeError(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, undo.ErrNotUndone):
		writeError(w, http.StatusConflict, "entry has not been undone")
	case errors.Is(err, undo.ErrRedoUnsupported):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventRedoExecute,
			Target:    req.AuditLogID,
			Status:    "failure",
			Params:    map[string]string{"error": err.Error()},
		})
		writeError(w, http.StatusInternalServerError, "redo failed")
	default:
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventRedoExecute,
			Target:    req.AuditLogID,
			Status:    "success",
			Params: map[string]string{
				"entry_id":  entryID,
				"audit_ref": req.AuditLogID,
			},
		})
		writeJSON(w, http.StatusOK, map[string]string{"redone_id": entryID})
	}
}

// joinIDs renders a small ID slice as a comma-separated audit param.
func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}
