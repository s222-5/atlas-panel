package server

import (
	"mime"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/atlas-panel/atlas/internal/models"
)

// handleFileStream streams a file with HTTP Range support (Accept-Ranges: bytes,
// 206 Partial Content). Used for video/audio seeking and media players.
func (s *Server) handleFileStream(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}

	f, info, err := s.filesystem(r).Open(path)
	if err != nil {
		s.writeFmError(w, err)
		return
	}
	defer f.Close()

	ext := filepath.Ext(info.Name())
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Accept-Ranges", "bytes")

	s.fileAudit(r, user, models.EventFileDownload, path, "success",
		map[string]string{
			"kind":  "stream",
			"bytes": strconv.FormatInt(info.Size(), 10),
		})

	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
