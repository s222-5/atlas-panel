package server

import (
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
)

// ---------------------------------------------------------------------------
// File manager endpoints (design doc §8.2/§8.3) — panel-user permissions.
// ---------------------------------------------------------------------------

// writeFmError maps filemanager/OS errors to the HTTP error contract.
func (s *Server) writeFmError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, filemanager.ErrInvalidPath), errors.Is(err, filemanager.ErrOutsideRoot),
		errors.Is(err, filemanager.ErrEncrypted):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, filemanager.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, filemanager.ErrNotEmptyDir):
		writeError(w, http.StatusConflict, err.Error())
	case os.IsNotExist(err):
		writeError(w, http.StatusNotFound, "not found")
	case os.IsPermission(err):
		writeError(w, http.StatusForbidden, "permission denied")
	default:
		writeError(w, http.StatusInternalServerError, "file operation failed")
	}
}

// requireFiles gates file endpoints on the manager being wired up.
func (s *Server) requireFiles(w http.ResponseWriter) bool {
	if s.opts.Files == nil {
		writeError(w, http.StatusServiceUnavailable, "file manager unavailable")
		return false
	}
	return true
}

// fileAudit logs a file event, returning the stored entry for undo refs.
func (s *Server) fileAudit(r *http.Request, user *models.User, event models.EventCode,
	target, status string, params map[string]string) *models.AuditLog {

	entry := audit.LogEntry{
		UserID:    user.ID,
		Username:  user.Username,
		EventCode: event,
		Target:    target,
		Status:    status,
		Params:    params,
	}
	entry.IPAddress = clientIP(r)
	stored, err := s.opts.Audit.Log(entry)
	if err != nil {
		log.Printf("server: audit write failed (%s): %v", event, err)
	}
	return stored
}

// fileUndoRef records an undo entry and returns the audit id the undo API
// consumes (empty string when nothing was recorded).
func (s *Server) fileUndoRef(record func(auditID string) error, entry *models.AuditLog) string {
	if s.opts.Undo == nil || entry == nil {
		return ""
	}
	if err := record(entry.ID); err != nil {
		log.Printf("server: undo record failed (%s): %v", entry.Target, err)
		return ""
	}
	return entry.ID
}

// auditIDOf returns the stored audit id ("" when audit write failed).
func auditIDOf(entry *models.AuditLog) string {
	if entry == nil {
		return ""
	}
	return entry.ID
}

// handleFileList lists a directory; without a path it returns the roots.
func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	q := r.URL.Query()
	if q.Get("path") == "" {
		writeJSON(w, http.StatusOK, map[string]any{"roots": s.opts.Files.Roots()})
		return
	}
	entries, err := s.opts.Files.List(q.Get("path"), q.Get("sort"), q.Get("order"))
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// handleFileStat returns metadata for one path.
func (s *Server) handleFileStat(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	entry, err := s.opts.Files.Stat(r.URL.Query().Get("path"))
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

// handleFileRead returns the full (size-capped) content of a file for editing.
func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	path := r.URL.Query().Get("path")
	data, partial, err := s.opts.Files.Read(path, s.opts.Files.Limits().MaxEditBytes)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry, err := s.opts.Files.Stat(path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"content": string(data), "partial": partial, "entry": entry,
	})
}
