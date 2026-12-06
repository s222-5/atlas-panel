package server

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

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
	case errors.Is(err, filemanager.ErrNotEmptyDir), errors.Is(err, filemanager.ErrNameConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, os.ErrPermission):
		writeError(w, http.StatusForbidden, "permission denied")
	default:
		writeError(w, http.StatusInternalServerError, "file operation failed")
	}
}

// requireFiles gates file endpoints on the manager being wired up.
func (s *Server) requireFiles(w http.ResponseWriter, r *http.Request) bool {
	if s.filesystem(r) == nil {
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
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	q := r.URL.Query()
	if q.Get("path") == "" {
		roots := s.filesystem(r).Roots()
		response := map[string]any{"roots": roots}
		if s.opts.Workspaces != nil && len(roots) == 1 {
			response["workspace_root"] = roots[0]
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	entries, err := s.filesystem(r).List(q.Get("path"), q.Get("sort"), q.Get("order"))
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// handleTrashList lists the entries of the trash box (§8.2 çöp kutusu).
func (s *Server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	entries, err := s.filesystem(r).ListTrash()
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// handleTrashMove moves a path into the trash box (§8.2 çöp kutusu).
func (s *Server) handleTrashMove(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req filePathRequest
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	trashPath, err := s.filesystem(r).Trash(req.Path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileDelete, req.Path, "success",
		map[string]string{"kind": "trash", "trash_path": trashPath})
	undoRef := s.fileUndoRef(func(id string) error {
		return s.opts.Undo.RecordFileRename(id, req.Path, trashPath)
	}, entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"trash_path": trashPath, "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleTrashRestore moves an entry back out of the trash box.
func (s *Server) handleTrashRestore(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req struct {
		Path string `json:"path"`
		Dest string `json:"dest"`
	}
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	dest := strings.TrimSpace(req.Dest)
	if dest == "" {
		dest = s.filesystem(r).Roots()[0]
	}
	restored, err := s.filesystem(r).Restore(req.Path, dest)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileCreate, restored, "success",
		map[string]string{"kind": "restore", "from": req.Path})
	undoRef := s.fileUndoRef(func(id string) error {
		return s.opts.Undo.RecordFileRename(id, req.Path, restored)
	}, entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"path": restored, "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleTrashEmpty removes every entry of the trash box.
func (s *Server) handleTrashEmpty(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	removed, err := s.filesystem(r).EmptyTrash()
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileDelete, s.filesystem(r).TrashDir(),
		"success", map[string]string{"kind": "empty_trash",
			"count": strconv.Itoa(removed)})
	writeJSON(w, http.StatusOK, map[string]any{
		"removed": removed, "reversible": false, "audit_id": auditIDOf(entry),
	})
}

// handleFileTree returns the folder tree under a root (§8.2 klasör ağacı).
func (s *Server) handleFileTree(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	q := r.URL.Query()
	path := q.Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	depth := 3
	if v := q.Get("depth"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 8 {
			depth = n
		}
	}
	nodes, err := s.filesystem(r).Tree(path, depth, 2000)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": nodes})
}

// handleFileStat returns metadata for one path.
func (s *Server) handleFileStat(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	entry, err := s.filesystem(r).Stat(r.URL.Query().Get("path"))
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

// handleFileRead returns the full (size-capped) content of a file for editing.
func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	path := r.URL.Query().Get("path")
	data, partial, err := s.filesystem(r).Read(path, s.filesystem(r).Limits().MaxEditBytes)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry, err := s.filesystem(r).Stat(path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"content": string(data), "partial": partial, "entry": entry,
	})
}
