package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
)

type filePairRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type filePathRequest struct {
	Path string `json:"path"`
}

// fileUser resolves the acting user or writes the auth error.
func (s *Server) fileUser(w http.ResponseWriter, r *http.Request) *models.User {
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return nil
	}
	_, user, err := s.actorFor(sess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return nil
	}
	return user
}

// handleFileMkdir creates a single directory (not undoable in v1).
func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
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
	if err := s.filesystem(r).Mkdir(req.Path); err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileCreate, req.Path, "success",
		map[string]string{"kind": "directory"})
	writeJSON(w, http.StatusOK, map[string]any{"reversible": false, "audit_id": auditIDOf(entry)})
}

// handleFileRename renames/moves a path with an undo record.
func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request, move bool) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req filePairRequest
	if err := decodeJSON(w, r, &req); err != nil ||
		strings.TrimSpace(req.From) == "" || strings.TrimSpace(req.To) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.filesystem(r).Rename(req.From, req.To); err != nil {
		s.writeFmError(w, err)
		return
	}
	params := map[string]string{"from": req.From, "to": req.To}
	if move {
		params["kind"] = "move"
	}
	entry := s.fileAudit(r, user, models.EventFileRename, req.To, "success", params)
	undoRef := s.fileUndoRef(func(id string) error {
		return s.opts.Undo.RecordFileRename(id, req.From, req.To)
	}, entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"reversible": undoRef != "", "undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

func (s *Server) handleFileRenamePath(w http.ResponseWriter, r *http.Request) {
	s.handleFileRename(w, r, false)
}

func (s *Server) handleFileMove(w http.ResponseWriter, r *http.Request) {
	s.handleFileRename(w, r, true)
}

// handleFileCopy copies a file or a whole directory tree; the copy is
// undoable (the created files are deleted again).
func (s *Server) handleFileCopy(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req filePairRequest
	if err := decodeJSON(w, r, &req); err != nil ||
		strings.TrimSpace(req.From) == "" || strings.TrimSpace(req.To) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	src, err := s.filesystem(r).Stat(req.From)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	var created []filemanager.CreatedFile
	if src.IsDir {
		// "to" is the destination directory for a folder copy.
		created, err = s.filesystem(r).CopyTreeWithDigests(req.From, req.To)
	} else {
		var file filemanager.CreatedFile
		file, err = s.filesystem(r).CopyWithDigest(req.From, req.To)
		created = []filemanager.CreatedFile{file}
	}
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileCreate, req.To, "success",
		map[string]string{"kind": "copy", "from": req.From,
			"count": strconv.Itoa(len(created))})
	undoRef := ""
	if len(created) > 0 {
		undoRef = s.fileUndoRef(func(id string) error { return s.opts.Undo.RecordWrittenFileCreates(id, created) }, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(created), "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleFileDelete removes a file (content captured for undo) or an empty dir.
func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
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
	cap, err := s.filesystem(r).Delete(req.Path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileDelete, req.Path, "success", nil)
	undoRef := ""
	if cap != nil {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordFileDelete(id, cap.Path, cap.Content, cap.Mode, cap.UID, cap.GID)
		}, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reversible": undoRef != "", "undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}
