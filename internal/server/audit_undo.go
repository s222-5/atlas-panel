package server

import (
	"errors"
	"log"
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
	if q.Get("actions") == "true" && s.opts.Undo != nil {
		actions := make(map[string]string)
		for _, entry := range result.Entries {
			if mode := s.opts.Undo.AuditAction(entry.ID); mode != "" {
				actions[entry.ID] = mode
			}
		}
		writeJSON(w, http.StatusOK, struct {
			*audit.QueryResult
			Actions map[string]string `json:"actions"`
		}{result, actions})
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
	sess *models.Session, actor undo.Actor, role models.Role, auditLogID string) bool {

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
	if s.opts.Root != nil && canUseRootMode(role) {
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
	actor, user, err := s.actorFor(sess)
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
	if !s.ensureRootForUndo(w, r, sess, actor, user.Role, req.AuditLogID) {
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
			"error":      ce.Error(),
			"conflict":   ce.Conflict,
			"undone_ids": undoneIDs,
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
	actor, user, err := s.actorFor(sess)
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
	if !s.ensureRootForUndo(w, r, sess, actor, user.Role, req.AuditLogID) {
		return
	}

	entryID, err := s.opts.Undo.Redo(r.Context(), actor, req.AuditLogID)
	var conflict *undo.ConflictError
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
	case errors.As(err, &conflict):
		writeError(w, http.StatusConflict, conflict.Conflict.Message)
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

// handleUndoRequests handles GET /api/undo/requests
// Superuser sees all requests, operator sees only own requests
func (s *Server) handleUndoRequests(w http.ResponseWriter, r *http.Request) {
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

	var requests []models.UndoRequest
	if user.Role == models.RoleSuperuser {
		// Superuser sees all requests
		requests, err = s.opts.Store.GetAllUndoRequests()
	} else if user.Role == models.RoleOperator {
		// Operator sees only own requests
		requests, err = s.opts.Store.GetUndoRequestsByRequester(user.ID)
	} else {
		writeError(w, http.StatusForbidden, "operator or superuser required")
		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch requests")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"requests": requests})
}

// handleUndoCancel handles POST /api/undo/cancel
// The requester can cancel their own pending request
func (s *Server) handleUndoCancel(w http.ResponseWriter, r *http.Request) {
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

	var req struct {
		RequestID string `json:"request_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RequestID == "" {
		writeError(w, http.StatusBadRequest, "request_id required")
		return
	}

	// Get the request
	s.undoRequests.Lock()
	defer s.undoRequests.Unlock()
	request, err := s.opts.Store.GetUndoRequestByID(req.RequestID)
	if err != nil {
		writeError(w, http.StatusNotFound, "request not found")
		return
	}

	// Check if the requester is the original requester
	if request.RequesterID != user.ID {
		writeError(w, http.StatusForbidden, "can only cancel own request")
		return
	}

	if request.Status != "pending" {
		writeError(w, http.StatusConflict, "request not in pending state")
		return
	}

	// Cancel the request
	request.Status = "cancelled"
	request.DecidedBy = user.ID
	request.DecidedAt = time.Now().UTC()
	request.DecisionNote = "cancelled by requester"

	if err := s.opts.Store.UpdateUndoRequest(*request); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update request")
		return
	}

	// Send notification
	s.sendUndoCancelledNotification(request)

	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// handleUndoRequest handles POST /api/udo/request
// Operator can request undo for reversible events not already having a pending request
func (s *Server) handleUndoRequest(w http.ResponseWriter, r *http.Request) {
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
	if user.Role != models.RoleOperator && user.Role != models.RoleSuperuser {
		writeError(w, http.StatusForbidden, "operator or superuser required")
		return
	}

	var req struct {
		AuditLogID string `json:"audit_log_id"`
		Reason     string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AuditLogID == "" {
		writeError(w, http.StatusBadRequest, "audit_log_id required")
		return
	}
	if req.Reason == "" {
		writeError(w, http.StatusBadRequest, "reason required")
		return
	}

	// Check if already has pending request
	s.undoRequests.Lock()
	defer s.undoRequests.Unlock()
	existing, err := s.opts.Store.GetUndoRequestByAuditLog(req.AuditLogID)
	if err == nil && existing.Status == "pending" {
		if existing.DecidedExpiresAt.IsZero() || time.Now().Before(existing.DecidedExpiresAt) {
			writeError(w, http.StatusConflict, "already has pending undo request")
			return
		}
		existing.Status = "expired"
		if err := s.opts.Store.UpdateUndoRequest(*existing); err != nil {
			writeError(w, http.StatusInternalServerError, "undo request update failed")
			return
		}
	}

	// Get the audit log entry
	al, err := s.opts.Audit.GetAuditLogByID(req.AuditLogID)
	if err != nil {
		writeError(w, http.StatusNotFound, "audit log not found")
		return
	}

	// Only reversible events (those with undo entries) can be requested
	if al.Status != "success" {
		writeError(w, http.StatusBadRequest, "only successful events can be undone")
		return
	}

	entry, err := s.opts.Store.GetUndoEntryByAuditLog(req.AuditLogID)
	if errors.Is(err, db.ErrNotFound) || (err == nil && (entry.Undone || !time.Now().Before(entry.ExpiresAt))) {
		writeError(w, http.StatusConflict, "no active undo entry")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "undo lookup failed")
		return
	}
	// Create the request
	requestID := models.GenerateID()
	now := time.Now().UTC()
	expiryDays := 14
	if s.opts.Cfg.UndoRequestExpiryDays > 0 {
		expiryDays = s.opts.Cfg.UndoRequestExpiryDays
	}
	expiresAt := now.Add(time.Duration(expiryDays) * 24 * time.Hour) // expiry from config (default 14 days)

	request := models.UndoRequest{
		ID:            requestID,
		AuditLogID:    req.AuditLogID,
		RequesterID:   user.ID,
		RequesterName: user.Username,
		Reason:        req.Reason,
		Status:        "pending",
		Strategy:      "cancel",
		CreatedAt:     now,

		DecidedExpiresAt: expiresAt,
	}

	if err := s.opts.Store.CreateUndoRequest(request); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create undo request")
		return
	}

	// Send notifications to all superusers
	s.sendUndoRequestNotifications(request)

	writeJSON(w, http.StatusCreated, map[string]string{"request_id": requestID})
}

// handleAuditChainExport returns the last hash of the audit chain for external verification.
func (s *Server) handleAuditChainExport(w http.ResponseWriter, r *http.Request) {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Get the last audit log entry
	last, err := s.opts.Audit.GetLastAuditLog()
	if err != nil {
		writeError(w, http.StatusNotFound, "audit chain empty")
		return
	}

	// Return the hash for external verification
	writeJSON(w, http.StatusOK, map[string]string{"last_hash": last.Hash, "last_seq": strconv.FormatInt(last.Seq, 10)})
}

// sendUndoCancelledNotification notifies the requester that their undo request
// was cancelled (log stub; a real transport, e.g. WebSockets, would broadcast here).
func (s *Server) sendUndoCancelledNotification(request *models.UndoRequest) {
	log.Printf("undo request cancelled: %s by %s", request.ID, request.RequesterID)
}

// sendUndoRequestNotifications notifies superusers that a new undo request was created
// (log stub; a real transport would broadcast here).
func (s *Server) sendUndoRequestNotifications(request models.UndoRequest) {
	log.Printf("undo request created: %s by %s", request.ID, request.RequesterID)
}

// sendUndoAppliedNotification notifies the requester that their undo request was applied.
func (s *Server) sendUndoAppliedNotification(request *models.UndoRequest) {
	log.Printf("undo request applied: %s for %s", request.ID, request.RequesterID)
}

// sendUndoRejectedNotification notifies the requester that their undo request was rejected.
func (s *Server) sendUndoRejectedNotification(request *models.UndoRequest) {
	log.Printf("undo request rejected: %s for %s", request.ID, request.RequesterID)
}

// handleUndoApprove handles POST /api/undo/approve
// Superuser with active root mode approves and applies an undo request.
func (s *Server) handleUndoApprove(w http.ResponseWriter, r *http.Request) {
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
	if user.Role != models.RoleSuperuser {
		s.auditLog(r, audit.LogEntry{
			UserID:    user.ID,
			Username:  user.Username,
			EventCode: models.EventUndoUnauthorized,
			Target:    "undo-approve",
			Status:    "denied",
		})
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	if s.opts.Root == nil {
		writeError(w, http.StatusForbidden, "active root mode required")
		return
	}
	if _, active := s.opts.Root.IsActive(user.ID); !active {
		writeError(w, http.StatusForbidden, "active root mode required")
		return
	}

	if !s.requireUndoEngine(w) {
		return
	}

	var req struct {
		RequestID string `json:"request_id"`
		Strategy  string `json:"strategy,omitempty"`
		Note      string `json:"note,omitempty"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RequestID == "" {
		writeError(w, http.StatusBadRequest, "request_id required")
		return
	}

	s.undoRequests.Lock()
	defer s.undoRequests.Unlock()
	request, err := s.opts.Store.GetUndoRequestByID(req.RequestID)
	if err != nil {
		writeError(w, http.StatusNotFound, "undo request not found")
		return
	}
	if request.Status != "pending" {
		writeError(w, http.StatusConflict, "request not in pending state")
		return
	}

	if !request.DecidedExpiresAt.IsZero() && !time.Now().Before(request.DecidedExpiresAt) {
		writeError(w, http.StatusConflict, "undo request expired")
		return
	}
	strategy := undo.ResolutionCancel
	chosenStrat := request.Strategy
	if req.Strategy != "" {
		chosenStrat = req.Strategy
	}
	if chosenStrat == "force" {
		strategy = undo.ResolutionForce
	} else if chosenStrat == "cascade" {
		strategy = undo.ResolutionCascade
	}

	actor, _, err := s.actorFor(sess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}

	undoneIDs, err := s.opts.Undo.UndoByAuditLog(actor, request.AuditLogID, strategy)
	var ce *undo.ConflictError
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "undo entry not found")
		return
	case errors.Is(err, undo.ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
		return
	case errors.Is(err, undo.ErrAlreadyUndone):
		writeError(w, http.StatusConflict, "entry already undone")
		return
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":      ce.Error(),
			"conflict":   ce.Conflict,
			"undone_ids": undoneIDs,
		})
		return
	case err != nil:
		s.auditLog(r, audit.LogEntry{
			UserID:    actor.UserID,
			Username:  actor.Username,
			EventCode: models.EventUndoExecute,
			Target:    request.AuditLogID,
			Status:    "failure",
			Params:    map[string]string{"error": err.Error(), "request_id": request.ID},
		})
		writeError(w, http.StatusInternalServerError, "failed to apply undo: "+err.Error())
		return
	}

	now := time.Now().UTC()
	request.Status = "approved"
	request.DecidedBy = user.ID
	request.DecidedAt = now
	request.DecisionNote = req.Note
	if req.Strategy != "" {
		request.Strategy = req.Strategy
	}

	if err := s.opts.Store.UpdateUndoRequest(*request); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update undo request status")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUndoApproved,
		Target:    request.ID,
		Status:    "success",
		Params: map[string]string{
			"audit_log_id": request.AuditLogID,
			"requester_id": request.RequesterID,
			"strategy":     string(strategy),
			"force":        strconv.FormatBool(strategy == undo.ResolutionForce),
		},
	})

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUndoApplied,
		Target:    request.AuditLogID,
		Status:    "success",
		Params: map[string]string{
			"request_id":   request.ID,
			"undone_ids":   joinIDs(undoneIDs),
			"undone_count": strconv.Itoa(len(undoneIDs)),
		},
	})

	s.sendUndoAppliedNotification(request)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "approved",
		"undone_ids": undoneIDs,
	})
}

// handleUndoReject handles POST /api/undo/reject
// Superuser rejects an operator's undo request.
func (s *Server) handleUndoReject(w http.ResponseWriter, r *http.Request) {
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
	if user.Role != models.RoleSuperuser {
		s.auditLog(r, audit.LogEntry{
			UserID:    user.ID,
			Username:  user.Username,
			EventCode: models.EventUndoUnauthorized,
			Target:    "undo-reject",
			Status:    "denied",
		})
		writeError(w, http.StatusForbidden, "superuser required")
		return
	}

	var req struct {
		RequestID string `json:"request_id"`
		Reason    string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RequestID == "" {
		writeError(w, http.StatusBadRequest, "request_id required")
		return
	}
	if req.Reason == "" {
		writeError(w, http.StatusBadRequest, "reason required")
		return
	}

	s.undoRequests.Lock()
	defer s.undoRequests.Unlock()
	request, err := s.opts.Store.GetUndoRequestByID(req.RequestID)
	if err != nil {
		writeError(w, http.StatusNotFound, "undo request not found")
		return
	}
	if request.Status != "pending" {
		writeError(w, http.StatusConflict, "request not in pending state")
		return
	}

	now := time.Now().UTC()
	request.Status = "rejected"
	request.DecidedBy = user.ID
	request.DecidedAt = now
	request.DecisionNote = req.Reason

	if err := s.opts.Store.UpdateUndoRequest(*request); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update undo request status")
		return
	}

	s.auditLog(r, audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: models.EventUndoRejected,
		Target:    request.ID,
		Status:    "success",
		Params: map[string]string{
			"audit_log_id": request.AuditLogID,
			"requester_id": request.RequesterID,
			"reason":       req.Reason,
		},
	})

	s.sendUndoRejectedNotification(request)

	writeJSON(w, http.StatusOK, map[string]string{"status": "rejected"})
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
