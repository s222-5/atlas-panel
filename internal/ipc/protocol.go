// Package ipc provides the authenticated Unix-socket protocol used by the
// unprivileged panel process to send typed requests to the root helper
// process. Every request is a single newline-delimited JSON message that is
// signed with HMAC-SHA256 using a shared key created at first run.
//
// Free-form command execution is intentionally NOT part of this protocol;
// it is only reachable through the terminal feature (see design doc §4).
package ipc

import (
	"encoding/json"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

// Type identifies a typed helper request.
type Type string

// Supported request types. New typed operations are added here as modules
// are implemented; the helper rejects anything it does not know.
const (
	// TypePing reports helper liveness and basic environment information.
	TypePing Type = "ping"

	// TypeServiceList lists installed systemd services with their state.
	// Listing does not require root mode.
	TypeServiceList Type = "service.list"

	// TypeServiceAction performs start/stop/restart/enable/disable on a
	// unit. The helper refuses these unless req.RootMode is set.
	TypeServiceAction Type = "service.action"
)

// Request is a single panel -> helper message.
type Request struct {
	ID        string          `json:"id"`
	Type      Type            `json:"type"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	UserID    string          `json:"user_id"`
	Username  string          `json:"username"`
	RootMode  bool            `json:"root_mode"`
	Timestamp time.Time       `json:"timestamp"`
	MAC       string          `json:"mac"`
}

// Response is a single helper -> panel message.
type Response struct {
	ID      string          `json:"id"`
	OK      bool            `json:"ok"`
	Error   string          `json:"error,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// PingRequest is the payload of TypePing (empty; kept for clarity).
type PingRequest struct{}

// PingResponse is returned by the helper for TypePing.
type PingResponse struct {
	PID     int    `json:"pid"`
	GOOS    string `json:"goos"`
	GOARCH  string `json:"goarch"`
	Version string `json:"version"`
}

// ServiceListRequest is the payload of TypeServiceList (empty; kept for
// clarity).
type ServiceListRequest struct{}

// ServiceListResponse is returned by the helper for TypeServiceList.
type ServiceListResponse struct {
	Units []models.ServiceUnit `json:"units"`
}

// ServiceActionRequest is the payload of TypeServiceAction.
type ServiceActionRequest struct {
	Unit   string `json:"unit"`
	Action string `json:"action"` // start | stop | restart | enable | disable
}

// ServiceActionResponse is returned by the helper for TypeServiceAction.
type ServiceActionResponse struct {
	Before     models.ServiceUnit `json:"before"`
	After      models.ServiceUnit `json:"after"`
	Reversible bool               `json:"reversible"`
}

// ---------------------------------------------------------------------------
// System event request types (Stage 1: Sistem Olayları İzleme)
// ---------------------------------------------------------------------------

const (
	// TypeAuditSearch queries auditd records for executed commands.
	TypeAuditSearch Type = "audit.search"

	// TypeLoginsList lists login/logout and failed login records (last/lastb).
	TypeLoginsList Type = "logins.list"

	// TypeSudoList lists sudo/root usage records (auth.log/secure/journald).
	TypeSudoList Type = "sudo.list"
)

// ---------------------------------------------------------------------------
// audit.search
// ---------------------------------------------------------------------------

// AuditSearchRequest is the payload of TypeAuditSearch.
type AuditSearchRequest struct {
	User    string `json:"user,omitempty"`    // username or auid/uid filter
	AUID    string `json:"auid,omitempty"`    // audit user ID filter
	UID     string `json:"uid,omitempty"`     // user ID filter
	Start   string `json:"start,omitempty"`   // RFC3339
	End     string `json:"end,omitempty"`     // RFC3339
	Keyword string `json:"keyword,omitempty"` // command keyword filter
	Limit   int    `json:"limit,omitempty"`   // 1-200
	Offset  int    `json:"offset,omitempty"`  // >=0
}

// AuditSearchEntry is a single parsed auditd record.
type AuditSearchEntry struct {
	Time       string `json:"time"`    // RFC3339
	AUID       string `json:"auid"`    // audit user ID (session owner)
	UID        string `json:"uid"`     // user ID
	EUID       string `json:"euid"`    // effective user ID
	Exe        string `json:"exe"`     // executable path
	Args       string `json:"args"`    // command arguments
	Success    bool   `json:"success"` // success/failure
	TTY        string `json:"tty,omitempty"`
	Src        string `json:"src,omitempty"` // source IP/addr
	Privileged bool   `json:"privileged"`    // euid==0 or sudo
}

// AuditSearchResponse is returned by the helper for TypeAuditSearch.
type AuditSearchResponse struct {
	Entries []AuditSearchEntry `json:"entries"`
	Total   int                `json:"total"`
}

// ---------------------------------------------------------------------------
// logins.list
// ---------------------------------------------------------------------------

// LoginsListRequest is the payload of TypeLoginsList.
type LoginsListRequest struct {
	User   string `json:"user,omitempty"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// LoginEntry is a single login/logout record.
type LoginEntry struct {
	Time    string `json:"time"`
	User    string `json:"user"`
	TTY     string `json:"tty,omitempty"`
	Host    string `json:"host,omitempty"`
	Success bool   `json:"success"`
	Type    string `json:"type"` // login|logout|failed|reboot
}

// LoginsListResponse is returned by the helper for TypeLoginsList.
type LoginsListResponse struct {
	Entries []LoginEntry `json:"entries"`
	Total   int          `json:"total"`
}

// ---------------------------------------------------------------------------
// sudo.list
// ---------------------------------------------------------------------------

// SudoListRequest is the payload of TypeSudoList.
type SudoListRequest struct {
	User   string `json:"user,omitempty"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// SudoEntry is a single sudo usage record.
type SudoEntry struct {
	Time    string `json:"time"`
	User    string `json:"user"`
	TTY     string `json:"tty,omitempty"`
	CWD     string `json:"cwd,omitempty"`
	Command string `json:"command"`
	Success bool   `json:"success"`
}

// SudoListResponse is returned by the helper for TypeSudoList.
type SudoListResponse struct {
	Entries []SudoEntry `json:"entries"`
	Total   int         `json:"total"`
}
