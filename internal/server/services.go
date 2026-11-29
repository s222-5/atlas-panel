package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/services"
)

// ---------------------------------------------------------------------------
// Services (design doc §8.4)
// ---------------------------------------------------------------------------

// ipcCallTimeout bounds helper round trips from HTTP handlers.
const ipcCallTimeout = 30 * time.Second

type serviceActionRequest struct {
	Unit   string `json:"unit"`
	Action string `json:"action"`
}

// handleServiceList lists systemd services via the helper. Listing is
// allowed without root mode (§7); only state changes require elevation.
func (s *Server) handleServiceList(w http.ResponseWriter, r *http.Request) {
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
	if s.opts.IPC == nil {
		writeError(w, http.StatusServiceUnavailable, "helper unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), ipcCallTimeout)
	defer cancel()

	var resp ipc.ServiceListResponse
	err = s.opts.IPC.Call(ctx, ipc.RequestMeta{
		UserID:   user.ID,
		Username: user.Username,
	}, ipc.TypeServiceList, ipc.ServiceListRequest{}, &resp)
	if err != nil {
		if err == ipc.ErrHelperUnavailable {
			writeError(w, http.StatusServiceUnavailable, "helper unavailable")
			return
		}
		writeError(w, http.StatusBadGateway, "service listing failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": resp.Units})
}

// handleServiceAction performs an audited, root-gated service action.
func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request) {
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

	var req serviceActionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Unit = strings.TrimSpace(req.Unit)
	if !services.ValidUnitName(req.Unit) {
		writeError(w, http.StatusBadRequest, "invalid unit name")
		return
	}
	if !services.ValidAction(req.Action) {
		writeError(w, http.StatusBadRequest, "invalid action")
		return
	}

	// State changes require an active root session (§4/§7).
	if s.opts.Root == nil {
		writeError(w, http.StatusServiceUnavailable, "root mode unavailable")
		return
	}
	if _, rootActive := s.opts.Root.IsActive(sess.UserID); !rootActive {
		s.auditLog(r, audit.LogEntry{
			UserID:    user.ID,
			Username:  user.Username,
			EventCode: serviceEvent(req.Action),
			Target:    req.Unit,
			Status:    "denied",
			Params: map[string]string{
				"action": req.Action,
				"reason": "root mode required",
			},
		})
		writeError(w, http.StatusForbidden, "root mode required")
		return
	}
	if s.opts.IPC == nil {
		writeError(w, http.StatusServiceUnavailable, "helper unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ipcCallTimeout)
	defer cancel()

	var resp ipc.ServiceActionResponse
	err = s.opts.IPC.Call(ctx, ipc.RequestMeta{
		UserID:   user.ID,
		Username: user.Username,
		RootMode: true,
	}, ipc.TypeServiceAction, ipc.ServiceActionRequest{
		Unit:   req.Unit,
		Action: req.Action,
	}, &resp)
	if err != nil {
		s.auditLog(r, audit.LogEntry{
			UserID:    user.ID,
			Username:  user.Username,
			RootMode:  true,
			EventCode: serviceEvent(req.Action),
			Target:    req.Unit,
			Status:    "failure",
			Params:    map[string]string{"action": req.Action, "error": err.Error()},
		})
		status := http.StatusBadGateway
		if err == ipc.ErrHelperUnavailable {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, "service action failed")
		return
	}

	// Audit first — the undo record references this entry's ID (§9, §10).
	eventEntry := audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		RootMode:  true,
		EventCode: serviceEvent(req.Action),
		Target:    req.Unit,
		Status:    "success",
		Params: map[string]string{
			"action":           req.Action,
			"before_active":    fmt.Sprintf("%t", resp.Before.Active),
			"after_active":     fmt.Sprintf("%t", resp.After.Active),
			"before_unit_file": resp.Before.UnitFileState,
			"after_unit_file":  resp.After.UnitFileState,
			"before_sub_state": resp.Before.SubState,
			"after_sub_state":  resp.After.SubState,
		},
	}
	eventEntry.IPAddress = clientIP(r)
	auditEntry, err := s.opts.Audit.Log(eventEntry)
	if err != nil {
		log.Printf("server: audit write failed (%s): %v", eventEntry.EventCode, err)
	}

	// Undo record for reversible, actually-changed states. restart is
	// irreversible by design (§10); no-op changes need no undo.
	undoID := ""
	if auditEntry != nil && s.opts.Undo != nil {
		if _, reversible := services.InverseAction(req.Action); reversible &&
			(resp.Before.Active != resp.After.Active ||
				resp.Before.Enabled != resp.After.Enabled) {
			if id, err := s.opts.Undo.RecordServiceToggle(
				auditEntry.ID, req.Unit, req.Action, resp.Before); err == nil {
				undoID = id
			} else {
				log.Printf("server: undo record failed (%s): %v", req.Unit, err)
			}
		}
	}

	// The undo API works with the audit id; expose it next to the undo
	// entry id so the UI can call /api/undo directly after an action.
	auditID := ""
	if auditEntry != nil {
		auditID = auditEntry.ID
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"before":     resp.Before,
		"after":      resp.After,
		"reversible": undoID != "",
		"undo_id":    undoID,
		"audit_id":   auditID,
	})
}

// serviceEvent maps an action to its audit event code (§9).
func serviceEvent(action string) models.EventCode {
	switch action {
	case services.ActionStart:
		return models.EventServiceStart
	case services.ActionStop:
		return models.EventServiceStop
	case services.ActionRestart:
		return models.EventServiceRestart
	case services.ActionEnable:
		return models.EventServiceEnable
	case services.ActionDisable:
		return models.EventServiceDisable
	}
	return ""
}
