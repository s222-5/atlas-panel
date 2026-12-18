package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
)

// handleFolderDownload streams a folder (or several paths) as a zip archive
// without buffering it in memory (design doc §8.3).
func (s *Server) handleFolderDownload(w http.ResponseWriter, r *http.Request) {
	if !s.requireFiles(w, r) {
		return
	}
	user := s.fileUser(w, r)
	if user == nil {
		return
	}
	paths := r.URL.Query()["path"]
	if len(paths) == 0 {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	// Validate every path before streaming anything.
	for _, p := range paths {
		if _, err := s.filesystem(r).Stat(p); err != nil {
			s.writeFmError(w, err)
			return
		}
	}
	name := filemanager.ZipFileName(paths)

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
	w.WriteHeader(http.StatusOK)

	count, total, err := s.filesystem(r).WriteZipStream(w, paths)
	if err != nil {
		// The response is already committed; log the failure and stop.
		s.fileAudit(r, user, models.EventFileDownload, name, "failure",
			map[string]string{"error": err.Error()})
		return
	}
	s.fileAudit(r, user, models.EventFileDownload, name, "success",
		map[string]string{
			"count": strconv.Itoa(count),
			"bytes": strconv.FormatInt(total, 10),
		})
}
