package server

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/atlas-panel/atlas/internal/models"
)

var imageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".svg": true, ".ico": true, ".bmp": true,
}

func archiveExt(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, ".zip") || strings.HasSuffix(l, ".tar") ||
		strings.HasSuffix(l, ".tar.gz") || strings.HasSuffix(l, ".tgz")
}

func indexByte(b []byte, c byte) int {
	for i, v := range b {
		if v == c {
			return i
		}
	}
	return -1
}

// handleFilePreview returns a bounded preview: text, base64 image, archive
// listing, or a size-only marker for binary files (§8.2: first 64 KB).
func (s *Server) handleFilePreview(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	path := r.URL.Query().Get("path")
	entry, err := s.filesystem(r).Stat(path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if entry.IsDir {
		writeError(w, http.StatusBadRequest, "cannot preview a directory")
		return
	}
	if archiveExt(path) {
		entries, err := s.filesystem(r).ArchiveList(path)
		if err != nil {
			s.writeFmError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"kind": "archive", "entry": entry, "entries": entries})
		return
	}
	data, partial, err := s.filesystem(r).Read(path, s.filesystem(r).Limits().MaxPreviewBytes)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if imageExts[strings.ToLower(filepath.Ext(path))] {
		writeJSON(w, http.StatusOK, map[string]any{
			"kind": "image", "entry": entry, "partial": partial,
			"data_base64": base64.StdEncoding.EncodeToString(data),
		})
		return
	}
	if indexByte(data, 0) >= 0 {
		writeJSON(w, http.StatusOK, map[string]any{"kind": "binary", "entry": entry})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind": "text", "entry": entry, "partial": partial, "content": string(data),
	})
}

type fileWriteRequest struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// handleFileWrite creates or replaces a file, recording undo for edits.
func (s *Server) handleFileWrite(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	sess := userFromContext(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	_, user, err := s.actorFor(sess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unknown user")
		return
	}
	var req fileWriteRequest
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, original, err := s.filesystem(r).Write(req.Path, []byte(req.Content))
	if err != nil {
		s.writeFmError(w, err)
		return
	}

	event := models.EventFileModify
	if created {
		event = models.EventFileCreate
	}
	entry := s.fileAudit(r, user, event, req.Path, "success", map[string]string{
		"bytes": strconv.Itoa(len(req.Content)),
	})

	undoRef := ""
	afterHash := fmt.Sprintf("%x", sha256.Sum256([]byte(req.Content)))
	if created {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordWrittenFileCreate(id, req.Path, afterHash)
		}, entry)
	} else if original != nil {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordFileModifyAfter(id, original.Path,
				original.Content, original.Mode, original.UID, original.GID, afterHash)
		}, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created": created, "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}
