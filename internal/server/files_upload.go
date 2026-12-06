package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/transfer"
)

// ---------------------------------------------------------------------------
// Resumable transfers (design doc §8.3) — chunked upload with resume,
// SHA-256 verification and overwrite/rename/skip conflict policies.
// ---------------------------------------------------------------------------

// writeTransferError maps transfer errors to the HTTP error contract.
func (s *Server) writeTransferError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, transfer.ErrSessionNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, transfer.ErrSessionExpired):
		writeError(w, http.StatusGone, err.Error())
	case errors.Is(err, transfer.ErrSizeMismatch), errors.Is(err, transfer.ErrHashMismatch):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, transfer.ErrChunkRange), errors.Is(err, transfer.ErrBadRequest),
		errors.Is(err, transfer.ErrAlreadyDone):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, filemanager.ErrOutsideRoot), errors.Is(err, filemanager.ErrInvalidPath):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, filemanager.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "transfer failed")
	}
}

// newTransferID returns a random upload session id.
func newTransferID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().String()))
	}
	return hex.EncodeToString(b)
}

// isHex reports whether s consists only of hex digits.
func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			continue
		}
		return false
	}
	return len(s) > 0
}

type uploadInitRequest struct {
	Dir       string `json:"dir"`
	Name      string `json:"name"`
	RelPath   string `json:"rel_path"`
	Size      int64  `json:"size"`
	ChunkSize int64  `json:"chunk_size"`
	SHA256    string `json:"sha256"`
	Conflict  string `json:"conflict"`
}

// handleUploadInit starts a resumable upload session (§8.3).
func (s *Server) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	if s.opts.Transfers == nil {
		writeError(w, http.StatusServiceUnavailable, "transfer manager unavailable")
		return
	}
	var req uploadInitRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	dir := strings.TrimSpace(req.Dir)
	if dir == "" {
		writeError(w, http.StatusBadRequest, "dir is required")
		return
	}
	// The destination directory must resolve inside the managed roots.
	resolvedDir, err := s.filesystem(r).Resolve(dir)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if req.Size < 0 || req.Size > s.filesystem(r).Limits().MaxCopyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "upload exceeds size limit")
		return
	}
	hash := strings.ToLower(strings.TrimSpace(req.SHA256))
	if hash != "" && (len(hash) != 64 || !isHex(hash)) {
		writeError(w, http.StatusBadRequest, "invalid sha256")
		return
	}
	rel, err := filemanager.SafeRelativePath(req.RelPath)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	sess, err := s.opts.Transfers.Create(newTransferID(), user.ID, resolvedDir,
		req.Name, rel, req.Size, req.ChunkSize, hash,
		string(filemanager.ParseConflictPolicy(req.Conflict)))
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": sess.ID, "chunk_size": sess.ChunkSize,
		"received": sess.Received, "total": sess.TotalSize,
	})
}

// handleUploadChunk accepts one chunk of an upload session (§8.3).
func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	if s.opts.Transfers == nil {
		writeError(w, http.StatusServiceUnavailable, "transfer manager unavailable")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeError(w, http.StatusBadRequest, "invalid offset")
		return
	}
	length, err := strconv.ParseInt(r.URL.Query().Get("length"), 10, 64)
	if err != nil || length < 0 {
		writeError(w, http.StatusBadRequest, "invalid length")
		return
	}
	if length > transfer.MaxChunkSize {
		writeError(w, http.StatusRequestEntityTooLarge, "chunk exceeds size limit")
		return
	}
	sess, err := s.opts.Transfers.WriteChunk(id, user.ID, offset,
		http.MaxBytesReader(w, r.Body, transfer.MaxChunkSize), length)
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": sess.ID, "received": sess.Received, "total": sess.TotalSize,
	})
}

// handleUploadStatus reports the progress of an upload session and the byte
// ranges still missing (resume support, §8.3).
func (s *Server) handleUploadStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	if s.opts.Transfers == nil {
		writeError(w, http.StatusServiceUnavailable, "transfer manager unavailable")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	sess, err := s.opts.Transfers.Get(id, user.ID)
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	missing, err := s.opts.Transfers.MissingRanges(id, user.ID)
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": sess.ID, "received": sess.Received, "total": sess.TotalSize,
		"completed": sess.Completed, "missing": missing,
	})
}

// handleUploadComplete finalizes an upload: verifies the SHA-256 hash, moves
// the staged bytes into the managed roots, applies the conflict policy and
// records audit/undo entries (§8.3).
func (s *Server) handleUploadComplete(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	if s.opts.Transfers == nil {
		writeError(w, http.StatusServiceUnavailable, "transfer manager unavailable")
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sess, err := s.opts.Transfers.Get(req.ID, user.ID)
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	if sess.TotalSize > 0 && sess.Received != sess.TotalSize {
		writeError(w, http.StatusConflict, "upload is incomplete")
		return
	}
	sum, err := s.opts.Transfers.VerifyHash(req.ID, sess.Hash)
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	f, err := s.opts.Transfers.StagedFile(req.ID)
	if err != nil {
		s.writeTransferError(w, err)
		return
	}
	defer f.Close()

	capture := sess.TotalSize <= s.filesystem(r).Limits().MaxUndoFileBytes
	finalPath, created, original, skipped, err := s.filesystem(r).FinalizeUpload(
		sess.Dir, sess.Name, sess.RelPath, f,
		filemanager.ParseConflictPolicy(sess.Conflict), capture)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	if _, err := s.opts.Transfers.MarkCompleted(req.ID, finalPath, skipped); err != nil {
		s.writeTransferError(w, err)
		return
	}
	if skipped {
		writeJSON(w, http.StatusOK, map[string]any{
			"path": finalPath, "skipped": true, "reversible": false,
		})
		return
	}

	entry := s.fileAudit(r, user, models.EventFileUpload, finalPath, "success",
		map[string]string{
			"bytes":  strconv.FormatInt(sess.Received, 10),
			"sha256": sum,
		})
	undoRef := ""
	if created {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordWrittenFileCreate(id, finalPath, sum)
		}, entry)
	} else if original != nil {
		undoRef = s.fileUndoRef(func(id string) error {
			return s.opts.Undo.RecordFileModifyAfter(id, original.Path,
				original.Content, original.Mode, original.UID, original.GID, sum)
		}, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": finalPath, "created": created, "skipped": false,
		"sha256": sum, "reversible": undoRef != "",
		"undo_id": undoRef, "audit_id": auditIDOf(entry),
	})
}

// handleUploadCancel aborts an upload session and removes the staged bytes.
func (s *Server) handleUploadCancel(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	if s.opts.Transfers == nil {
		writeError(w, http.StatusServiceUnavailable, "transfer manager unavailable")
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.opts.Transfers.Cancel(req.ID, user.ID); err != nil {
		s.writeTransferError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
}
