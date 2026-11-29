// Package models defines all core domain types for Atlas Panel.
package models

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"time"
)

// ---------------------------------------------------------------------------
// Identity & UUID
// ---------------------------------------------------------------------------

// GenerateID creates a new UUID v4 string using crypto/rand.
func GenerateID() string {
	b := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Fallback: this should never happen on a healthy OS.
		panic("atlas: crypto/rand unavailable: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---------------------------------------------------------------------------
// Role
// ---------------------------------------------------------------------------

// Role represents a user's privilege level in the panel.
type Role string

const (
	RoleSuperuser Role = "superuser"
	RoleAdmin     Role = "admin"
	RoleOperator  Role = "operator"
	RoleUser      Role = "user"
	RoleViewer    Role = "viewer"
)

// ---------------------------------------------------------------------------
// User
// ---------------------------------------------------------------------------

// User represents a panel account.
type User struct {
	ID            string    `json:"id"`
	Username      string    `json:"username"`
	PasswordHash  string    `json:"password_hash"`
	Salt          string    `json:"salt"`
	TOTPSecret    string    `json:"totp_secret,omitempty"`
	TOTPEnabled   bool      `json:"totp_enabled"`
	RecoveryCodes []string  `json:"recovery_codes,omitempty"`
	Role          Role      `json:"role"`
	LinuxUser     string    `json:"linux_user,omitempty"` // mapped Linux account
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ---------------------------------------------------------------------------
// Session
// ---------------------------------------------------------------------------

// Session represents an authenticated browser session.
type Session struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	Token          string    `json:"token"`
	IPAddress      string    `json:"ip_address"`
	UserAgent      string    `json:"user_agent"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
	LastActivityAt time.Time `json:"last_activity_at"`
}

// ---------------------------------------------------------------------------
// RootSession — time-bound privilege escalation
// ---------------------------------------------------------------------------

// RootSession represents an active root-mode elevation.
type RootSession struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	SessionID string    `json:"session_id"`
	StartedAt time.Time `json:"started_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Active    bool      `json:"active"`
}

// ---------------------------------------------------------------------------
// ServiceUnit — systemd service state reported by the helper
// ---------------------------------------------------------------------------

// ServiceUnit describes one systemd service unit as reported by the root
// helper (design doc §8.4).
type ServiceUnit struct {
	Name          string `json:"name"`
	Description   string `json:"description,omitempty"`
	LoadState     string `json:"load_state"`      // loaded | not-found | masked | bad
	ActiveState   string `json:"active_state"`    // active | inactive | failed | activating
	SubState      string `json:"sub_state"`       // running | exited | dead | ...
	UnitFileState string `json:"unit_file_state"` // enabled | disabled | static | masked
	Active        bool   `json:"active"`
	Enabled       bool   `json:"enabled"`
}

// ---------------------------------------------------------------------------
// EventCode — auditable event identifiers
// ---------------------------------------------------------------------------

// EventCode is a string enum for audit log event types.
type EventCode string

const (
	EventFileCreate       EventCode = "FILE_CREATE"
	EventFileDelete       EventCode = "FILE_DELETE"
	EventFileModify       EventCode = "FILE_MODIFY"
	EventFileRename       EventCode = "FILE_RENAME"
	EventFileChmod        EventCode = "FILE_CHMOD"
	EventFileChown        EventCode = "FILE_CHOWN"
	EventFileUpload       EventCode = "FILE_UPLOAD"
	EventFileDownload     EventCode = "FILE_DOWNLOAD"
	EventServiceStart     EventCode = "SERVICE_START"
	EventServiceStop      EventCode = "SERVICE_STOP"
	EventServiceRestart   EventCode = "SERVICE_RESTART"
	EventServiceEnable    EventCode = "SERVICE_ENABLE"
	EventServiceDisable   EventCode = "SERVICE_DISABLE"
	EventProcessSignal    EventCode = "PROCESS_SIGNAL"
	EventPackageInstall   EventCode = "PACKAGE_INSTALL"
	EventPackageRemove    EventCode = "PACKAGE_REMOVE"
	EventPackageUpdate    EventCode = "PACKAGE_UPDATE"
	EventFirewallAdd      EventCode = "FIREWALL_RULE_ADD"
	EventFirewallDelete   EventCode = "FIREWALL_RULE_DELETE"
	EventCronCreate       EventCode = "CRON_CREATE"
	EventCronModify       EventCode = "CRON_MODIFY"
	EventCronDelete       EventCode = "CRON_DELETE"
	EventUserLogin        EventCode = "USER_LOGIN"
	EventUserLogout       EventCode = "USER_LOGOUT"
	EventUserCreate       EventCode = "USER_CREATE"
	EventUserDelete       EventCode = "USER_DELETE"
	EventUserModify       EventCode = "USER_MODIFY"
	EventRootModeStart    EventCode = "ROOT_MODE_START"
	EventRootModeEnd      EventCode = "ROOT_MODE_END"
	EventSystemReboot     EventCode = "SYSTEM_REBOOT"
	EventSystemShutdown   EventCode = "SYSTEM_SHUTDOWN"
	EventTerminalOpen     EventCode = "TERMINAL_OPEN"
	EventTerminalClose    EventCode = "TERMINAL_CLOSE"
	EventUndoExecute      EventCode = "UNDO_EXECUTE"
	EventRedoExecute      EventCode = "REDO_EXECUTE"
	EventRecoveryReset    EventCode = "RECOVERY_RESET"
	EventSystemEventView  EventCode = "SYSTEM_EVENT_VIEW"
	EventUndoRequest      EventCode = "UNDO_REQUEST"
	EventUndoApproved     EventCode = "UNDO_APPROVED"
	EventUndoRejected     EventCode = "UNDO_REJECTED"
	EventUndoApplied      EventCode = "UNDO_APPLIED"
	EventUndoCancelled    EventCode = "UNDO_CANCELLED"
	EventUndoUnauthorized EventCode = "UNDO_UNAUTHORIZED_ATTEMPT"
)

// ---------------------------------------------------------------------------
// AuditLog — chained, tamper-evident log entry
// ---------------------------------------------------------------------------

// AuditLog is a single entry in the cryptographic audit chain.
type AuditLog struct {
	ID        string            `json:"id"`
	Seq       int64             `json:"seq"`
	PrevHash  string            `json:"prev_hash"`
	Hash      string            `json:"hash"`
	Timestamp time.Time         `json:"timestamp"`
	UserID    string            `json:"user_id"`
	Username  string            `json:"username"`
	RootMode  bool              `json:"root_mode"`
	EventCode EventCode         `json:"event_code"`
	Params    map[string]string `json:"params,omitempty"`
	Target    string            `json:"target"`
	Status    string            `json:"status"` // "success" | "failure" | "denied"
	IPAddress string            `json:"ip_address"`
}

// ---------------------------------------------------------------------------
// UndoType — types of reversible operations
// ---------------------------------------------------------------------------

// UndoType classifies what kind of operation an undo entry reverses.
type UndoType string

const (
	UndoFileCreate    UndoType = "file_create"
	UndoFileModify    UndoType = "file_modify"
	UndoFileDelete    UndoType = "file_delete"
	UndoFileRename    UndoType = "file_rename"
	UndoChmod         UndoType = "chmod"
	UndoChown         UndoType = "chown"
	UndoServiceToggle UndoType = "service_toggle"
)

// ---------------------------------------------------------------------------
// UndoEntry — reversible operation record
// ---------------------------------------------------------------------------

// UndoEntry stores the information needed to reverse an operation.
type UndoEntry struct {
	ID             string            `json:"id"`
	AuditLogID     string            `json:"audit_log_id"`
	Type           UndoType          `json:"type"`
	OriginalPath   string            `json:"original_path,omitempty"`
	NewPath        string            `json:"new_path,omitempty"` // for renames
	BackupBlobHash string            `json:"backup_blob_hash,omitempty"`
	OriginalMode   os.FileMode       `json:"original_mode,omitempty"`
	OriginalUID    int               `json:"original_uid,omitempty"`
	OriginalGID    int               `json:"original_gid,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	ExpiresAt      time.Time         `json:"expires_at"`
	Undone         bool              `json:"undone"`
}

// ---------------------------------------------------------------------------
// UndoRequest — request to reverse a successful event
// ---------------------------------------------------------------------------

// UndoRequest stores an operator's request to undo a successful event.
type UndoRequest struct {
	ID               string    `json:"id"`
	AuditLogID       string    `json:"audit_log_id"`
	RequesterID      string    `json:"requester_id"`
	RequesterName    string    `json:"requester_name,omitempty"`
	Reason           string    `json:"reason,omitempty"`
	Status           string    `json:"status"`             // "pending" | "approved" | "rejected" | "cancelled"
	Strategy         string    `json:"strategy,omitempty"` // "cancel" | "cascade" | "force"
	DecidedBy        string    `json:"decided_by,omitempty"`
	DecidedAt        time.Time `json:"decided_at,omitempty"`
	DecisionNote     string    `json:"decision_note,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	DecidedExpiresAt time.Time `json:"decided_expires_at,omitempty"`
}

// ---------------------------------------------------------------------------
// Snippet — saved terminal command
// ---------------------------------------------------------------------------

// Snippet is a saved terminal command for quick insertion.
type Snippet struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	Command   string    `json:"command"`
	CreatedAt time.Time `json:"created_at"`
}
