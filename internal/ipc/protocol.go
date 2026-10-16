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
