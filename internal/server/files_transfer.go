package server

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
)

// handleFileDownload streams a single file as an attachment (§8.3). Folder
// downloads (streamed zip) land with the transfer phase.
func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	path := r.URL.Query().Get("path")
	entry, err := s.filesystem(r).Stat(path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if entry.IsDir {
		writeError(w, http.StatusBadRequest, "directory download is not supported yet")
		return
	}
	file, info, err := s.filesystem(r).Open(path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	defer file.Close()
	if info.Size() > s.filesystem(r).Limits().MaxCopyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file exceeds download limit")
		return
	}
	size := strconv.FormatInt(info.Size(), 10)
	s.fileAudit(r, user, models.EventFileDownload, path, "success", map[string]string{"bytes": size})

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+strings.ReplaceAll(filepath.Base(path), `"`, "")+`"`)
	w.Header().Set("Content-Length", size)
	_, _ = io.CopyN(w, file, info.Size())
}

// handleFileUpload stores an uploaded file (multipart field "file") into the
// directory given by form field "dir".
func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	fh, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer fh.Close()
	name := filepath.Base(strings.TrimSpace(header.Filename))
	if name == "" || name == "." || name == ".." {
		writeError(w, http.StatusBadRequest, "invalid file name")
		return
	}
	dir := r.FormValue("dir")
	if strings.TrimSpace(dir) == "" {
		writeError(w, http.StatusBadRequest, "dir field is required")
		return
	}
	data, err := io.ReadAll(io.LimitReader(fh, s.filesystem(r).Limits().MaxCopyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "upload read failed")
		return
	}
	if int64(len(data)) > s.filesystem(r).Limits().MaxCopyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "upload exceeds size limit")
		return
	}
	dest, err := s.filesystem(r).Resolve(filepath.Join(dir, name))
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	created, original, err := s.filesystem(r).Write(dest, data)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileUpload, dest, "success",
		map[string]string{"bytes": strconv.Itoa(len(data))})
	undoRef := ""
	afterHash := fmt.Sprintf("%x", sha256.Sum256(data))
	if created {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordWrittenFileCreate(id, dest, afterHash)
		}, entry)
	} else if original != nil {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordFileModifyAfter(id, original.Path,
				original.Content, original.Mode, original.UID, original.GID, afterHash)
		}, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": dest, "created": created, "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleArchiveList lists archive members (virtual browsing, §8.2).
func (s *Server) handleArchiveList(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	if userFromContext(r) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	entries, err := s.filesystem(r).ArchiveList(r.URL.Query().Get("path"))
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

type archiveExtractRequest struct {
	Archive string   `json:"archive"`
	Dest    string   `json:"dest"`
	Members []string `json:"members"`
}

type archiveCreateRequest struct {
	Paths []string `json:"paths"`
	Dest  string   `json:"dest"`
}

// handleArchiveCreate compresses the given files into a zip (§8.2).
func (s *Server) handleArchiveCreate(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req archiveCreateRequest
	if err := decodeJSON(w, r, &req); err != nil ||
		strings.TrimSpace(req.Dest) == "" || len(req.Paths) == 0 {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, err := s.filesystem(r).CreateZipWithDigest(req.Dest, req.Paths)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	entry := s.fileAudit(r, user, models.EventFileCreate, req.Dest, "success",
		map[string]string{"kind": "compress", "count": strconv.Itoa(len(req.Paths))})
	undoRef := s.fileUndoRef(func(id string) error {
		return s.opts.Undo.RecordWrittenFileCreate(id, created.Path, created.SHA256)
	}, entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(req.Paths), "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleArchiveExtract unpacks an archive; every created file gets an undo
// record so the whole extraction can be reverted (§8.2: çıkarma kayda düşer).
func (s *Server) handleArchiveExtract(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	var req archiveExtractRequest
	if err := decodeJSON(w, r, &req); err != nil ||
		strings.TrimSpace(req.Archive) == "" || strings.TrimSpace(req.Dest) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, err := s.filesystem(r).ExtractMembersWithDigests(req.Archive, req.Dest, req.Members)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	files := filemanager.CreatedPaths(created)
	entry := s.fileAudit(r, user, models.EventFileCreate, req.Archive, "success",
		map[string]string{"kind": "extract", "count": strconv.Itoa(len(files))})
	undoRef := ""
	if len(files) > 0 {
		undoRef = s.fileUndoRef(func(id string) error { return s.opts.Undo.RecordWrittenFileCreates(id, created) }, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"files": files, "count": len(files),
		"reversible": undoRef != "", "undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}
