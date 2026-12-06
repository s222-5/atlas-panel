package server

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/atlas-panel/atlas/internal/models"
)

type fileChmodRequest struct {
	Path string `json:"path"`
	Mode string `json:"mode"` // octal, e.g. "0644"
}

type fileChownRequest struct {
	Path string `json:"path"`
	UID  int    `json:"uid"`
	GID  int    `json:"gid"`
}

// handleFileChmod changes permission bits (checkboxes UI, §8.2).
func (s *Server) handleFileChmod(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req fileChmodRequest
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	modeVal, err := strconv.ParseUint(strings.TrimPrefix(req.Mode, "0o"), 8, 32)
	if err != nil || modeVal > 0o7777 {
		writeError(w, http.StatusBadRequest, "invalid mode (want octal like 0644)")
		return
	}
	before, err := s.filesystem(r).Stat(req.Path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if err := s.filesystem(r).Chmod(req.Path, os.FileMode(modeVal)); err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileChmod, req.Path, "success",
		map[string]string{"before": before.Mode, "after": req.Mode})
	origMode := before.Mode
	undoRef := s.fileUndoRef(func(id string) error {
		prev, err := strconv.ParseUint(strings.TrimPrefix(origMode, "0o"), 8, 32)
		if err != nil {
			return err
		}
		return s.opts.Undo.RecordChmod(id, req.Path, os.FileMode(prev))
	}, entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"reversible": undoRef != "", "undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleFileChown changes ownership (OS permissions decide success).
func (s *Server) handleFileChown(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req fileChownRequest
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	before, err := s.filesystem(r).Stat(req.Path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if err := s.filesystem(r).Chown(req.Path, req.UID, req.GID); err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileChown, req.Path, "success",
		map[string]string{
			"before_uid": strconv.Itoa(before.UID), "before_gid": strconv.Itoa(before.GID),
			"after_uid": strconv.Itoa(req.UID), "after_gid": strconv.Itoa(req.GID),
		})
	undoRef := s.fileUndoRef(func(id string) error {
		return s.opts.Undo.RecordChown(id, req.Path, before.UID, before.GID)
	}, entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"reversible": undoRef != "", "undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleFileSearch performs a bounded name search under a directory.
func (s *Server) handleFileSearch(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	q := r.URL.Query()
	if q.Get("path") == "" || q.Get("q") == "" {
		writeError(w, http.StatusBadRequest, "path and q are required")
		return
	}
	entries, err := s.filesystem(r).Search(q.Get("path"), q.Get("q"), 6)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}
