package filemanager

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry describes one filesystem item for the UI (§8.2).
type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"` // octal permission bits, e.g. "0644"
	ModTime string `json:"mod_time"`
	UID     int    `json:"uid"`
	GID     int    `json:"gid"`
}

func newEntry(path string, fi os.FileInfo) Entry {
	uid, gid := ownerIDs(fi)
	return Entry{
		Name:    fi.Name(),
		Path:    path,
		IsDir:   fi.IsDir(),
		Size:    fi.Size(),
		Mode:    fmt.Sprintf("%04o", fi.Mode().Perm()),
		ModTime: modTime(fi).Format("2006-01-02T15:04:05Z07:00"),
		UID:     uid,
		GID:     gid,
	}
}

// sortEntries orders entries: directories first, then by the requested key.
func sortEntries(entries []Entry, by, order string) {
	desc := strings.EqualFold(order, "desc")
	keyLess := func(a, b Entry) bool { return a.Name < b.Name }
	switch by {
	case "size":
		keyLess = func(a, b Entry) bool { return a.Size < b.Size }
	case "mtime":
		keyLess = func(a, b Entry) bool { return a.ModTime < b.ModTime }
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		if desc {
			return keyLess(entries[j], entries[i])
		}
		return keyLess(entries[i], entries[j])
	})
}

// List resolves a directory and returns its entries.
func (m *Manager) List(path, by, order string) ([]Entry, error) {
	p, err := m.Resolve(path)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(des))
	for _, de := range des {
		fi, err := de.Info()
		if err != nil {
			continue // raced away; skip
		}
		entries = append(entries, newEntry(filepath.Join(p, de.Name()), fi))
	}
	sortEntries(entries, by, order)
	return entries, nil
}

// Stat returns metadata for a single path.
func (m *Manager) Stat(path string) (Entry, error) {
	p, err := m.Resolve(path)
	if err != nil {
		return Entry{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return Entry{}, err
	}
	return newEntry(p, fi), nil
}

// Read returns file content capped at limit bytes (partial=true when cut).
func (m *Manager) Read(path string, limit int64) (data []byte, partial bool, err error) {
	p, err := m.Resolve(path)
	if err != nil {
		return nil, false, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, false, err
	}
	if fi.IsDir() {
		return nil, false, ErrInvalidPath
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > limit {
		return data[:limit], true, nil
	}
	return data, false, nil
}

// Write atomically creates or replaces a file. When the file already existed
// its original content/mode/owner is returned as a Capture for undo (or an
// error when the original exceeds the capture limit).
func (m *Manager) Write(path string, data []byte) (created bool, original *Capture, err error) {
	p, err := m.Resolve(path)
	if err != nil {
		return false, nil, err
	}
	fi, statErr := os.Stat(p)
	exists := statErr == nil
	if exists && fi.IsDir() {
		return false, nil, ErrInvalidPath
	}
	if exists {
		original, err = captureFile(p, fi, m.limits.MaxUndoFileBytes)
		if err != nil {
			return false, nil, err
		}
	}
	mode := os.FileMode(0o644)
	if exists {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".atlas-tmp-*")
	if err != nil {
		return false, nil, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return false, nil, err
	}
	if err := tmp.Close(); err != nil {
		return false, nil, err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return false, nil, err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return false, nil, err
	}
	return !exists, original, nil
}
