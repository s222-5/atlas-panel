package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/system"
)

// maxSystemEventsPageSize caps the page_size for /api/system-events.
const maxSystemEventsPageSize = 200

// systemEvent is a normalized entry returned to the frontend.
type systemEvent struct {
	Time       string `json:"time"`
	Type       string `json:"type"`
	User       string `json:"user"`
	AUID       string `json:"auid,omitempty"`
	UID        string `json:"uid,omitempty"`
	EUID       string `json:"euid,omitempty"`
	Command    string `json:"command,omitempty"`
	Args       string `json:"args,omitempty"`
	TTY        string `json:"tty,omitempty"`
	Host       string `json:"host,omitempty"`
	Src        string `json:"src,omitempty"`
	Success    bool   `json:"success"`
	Privileged bool   `json:"privileged"`
}

// handleSystemEvents returns filtered, paginated system events from the root
// helper via IPC. Role: at least operator; viewer cannot access.
func (s *Server) handleSystemEvents(w http.ResponseWriter, r *http.Request) {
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
	if user.Role != models.RoleSuperuser && user.Role != models.RoleAdmin && user.Role != models.RoleOperator {
		s.auditLog(r, audit.LogEntry{
			UserID:    user.ID,
			Username:  user.Username,
			EventCode: models.EventSystemEventView,
			Target:    "system-events",
			Status:    "denied",
		})
		writeError(w, http.StatusForbidden, "operator or superuser required")
		return
	}

	q := r.URL.Query()
	eventType := q.Get("type")
	privileged := q.Get("privileged")
	userFilter := q.Get("user")
	start := q.Get("start")
	end := q.Get("end")

	page, _ := strconv.Atoi(q.Get("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize <= 0 || pageSize > maxSystemEventsPageSize {
		pageSize = maxSystemEventsPageSize
	}

	if start != "" {
		if _, err := time.Parse(time.RFC3339, start); err != nil {
			writeError(w, http.StatusBadRequest, "invalid start time (want RFC3339)")
			return
		}
	}
	if end != "" {
		if _, err := time.Parse(time.RFC3339, end); err != nil {
			writeError(w, http.StatusBadRequest, "invalid end time (want RFC3339)")
			return
		}
	}

	if s.opts.IPC == nil {
		writeError(w, http.StatusServiceUnavailable, "helper unavailable")
		return
	}

	ctx := r.Context()
	var all []systemEvent

	meta := ipc.RequestMeta{
		UserID:   sess.UserID,
		Username: user.Username,
	}

	// audit.search — command events
	if eventType == "" || eventType == "all" || eventType == "command" {
		var resp ipc.AuditSearchResponse
		if err := s.opts.IPC.Call(ctx, meta, ipc.TypeAuditSearch, ipc.AuditSearchRequest{
			User:   userFilter,
			Start:  start,
			End:    end,
			Limit:  pageSize * 3,
			Offset: 0,
		}, &resp); err != nil {
			if err != system.ErrAuditdUnavailable {
				writeError(w, http.StatusInternalServerError, "system event query failed")
				return
			}
		}
		for _, e := range resp.Entries {
			if privileged == "privileged" && !e.Privileged {
				continue
			}
			if privileged == "unprivileged" && e.Privileged {
				continue
			}
			if userFilter != "" && e.AUID != userFilter && e.UID != userFilter {
				continue
			}
			all = append(all, systemEvent{
				Time:       e.Time,
				Type:       "command",
				User:       e.AUID,
				AUID:       e.AUID,
				UID:        e.UID,
				EUID:       e.EUID,
				Command:    e.Exe,
				Args:       e.Args,
				TTY:        e.TTY,
				Src:        e.Src,
				Success:    e.Success,
				Privileged: e.Privileged,
			})
		}
	}

	// logins.list — login events
	if eventType == "" || eventType == "all" || eventType == "login" {
		var resp ipc.LoginsListResponse
		if err := s.opts.IPC.Call(ctx, meta, ipc.TypeLoginsList, ipc.LoginsListRequest{
			User:   userFilter,
			Start:  start,
			End:    end,
			Limit:  pageSize * 3,
			Offset: 0,
		}, &resp); err != nil {
			writeError(w, http.StatusInternalServerError, "login query failed")
			return
		}
		for _, e := range resp.Entries {
			if privileged == "privileged" {
				continue
			}
			if userFilter != "" && e.User != userFilter {
				continue
			}
			all = append(all, systemEvent{
				Time:       e.Time,
				Type:       "login",
				User:       e.User,
				TTY:        e.TTY,
				Host:       e.Host,
				Success:    e.Success,
				Privileged: false,
			})
		}
	}

	// sudo.list — sudo events
	if eventType == "" || eventType == "all" || eventType == "sudo" {
		var resp ipc.SudoListResponse
		if err := s.opts.IPC.Call(ctx, meta, ipc.TypeSudoList, ipc.SudoListRequest{
			User:   userFilter,
			Start:  start,
			End:    end,
			Limit:  pageSize * 3,
			Offset: 0,
		}, &resp); err != nil {
			writeError(w, http.StatusInternalServerError, "sudo query failed")
			return
		}
		for _, e := range resp.Entries {
			if userFilter != "" && e.User != userFilter {
				continue
			}
			all = append(all, systemEvent{
				Time:       e.Time,
				Type:       "sudo",
				User:       e.User,
				TTY:        e.TTY,
				Command:    e.Command,
				Success:    e.Success,
				Privileged: true,
			})
		}
	}

	// Sort by time descending (newest first).
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if all[j].Time > all[i].Time {
				all[i], all[j] = all[j], all[i]
			}
		}
	}

	// Client-side pagination.
	total := len(all)
	offset := (page - 1) * pageSize
	if offset > total {
		offset = total
	}
	pageEntries := all[offset:]
	if len(pageEntries) > pageSize {
		pageEntries = pageEntries[:pageSize]
	}

	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"entries":     pageEntries,
		"total":       total,
		"page":        page,
		"page_size":   pageSize,
		"total_pages": totalPages,
	})
}
