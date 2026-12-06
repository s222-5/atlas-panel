// Package filemanager implements the design-doc §8.2 file manager core:
// safe path resolution (traversal + symlink escape), filesystem operations
// with undo captures, and archive handling with zip-slip/resource limits.
//
// All operations run with the panel process's OS permissions; paths outside
// the configured roots are rejected before any syscall touches them.
package filemanager

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Sentinel errors mapped to HTTP statuses by the server layer.
var (
	ErrOutsideRoot  = errors.New("filemanager: path outside allowed roots")
	ErrInvalidPath  = errors.New("filemanager: invalid path")
	ErrTooLarge     = errors.New("filemanager: file too large")
	ErrEncrypted    = errors.New("filemanager: encrypted archives are not supported")
	ErrNameConflict = errors.New("filemanager: no unused name found for the item")
	ErrNotEmptyDir  = errors.New("filemanager: directory not empty")
)

// Limits bounds resource usage of file operations (design doc §12).
type Limits struct {
	MaxPreviewBytes  int64 // preview/first-chunk reads
	MaxEditBytes     int64 // full-file edit buffer
	MaxUndoFileBytes int64 // content captured for delete/modify undo
	MaxCopyBytes     int64 // single copy/move payload
	MaxArchiveFiles  int   // files inside an archive op
	MaxArchiveBytes  int64 // uncompressed bytes inside an archive op
	MaxArchiveDepth  int   // nested directory depth inside archives
	MaxSearchResults int   // search result cap
}

// DefaultLimits returns the built-in resource limits.
func DefaultLimits() Limits {
	return Limits{
		MaxPreviewBytes:  64 << 10,  // 64 KB (design doc §8.2)
		MaxEditBytes:     4 << 20,   // 4 MB
		MaxUndoFileBytes: 64 << 20,  // 64 MB
		MaxCopyBytes:     256 << 20, // 256 MB
		MaxArchiveFiles:  10000,     //
		MaxArchiveBytes:  1 << 30,   // 1 GB
		MaxArchiveDepth:  32,        //
		MaxSearchResults: 500,       //
	}
}

// Manager exposes validated filesystem operations over a set of roots.
type Manager struct {
	roots  []string
	limits Limits
}

// New builds a Manager. Roots must be absolute; an empty list defaults to "/"
// (the panel process's OS permissions remain the real boundary).
func New(roots []string, limits Limits) (*Manager, error) {
	clean := make([]string, 0, len(roots))
	for _, r := range roots {
		r = filepath.Clean(strings.TrimSpace(r))
		if r == "" {
			continue
		}
		if !filepath.IsAbs(r) {
			return nil, fmt.Errorf("filemanager: root %q must be absolute", r)
		}
		clean = append(clean, r)
	}
	if len(clean) == 0 {
		clean = []string{string(filepath.Separator)}
		log.Printf("filemanager: no roots configured, defaulting to \"/\" — restrict file_roots in production config")
	}
	// Canonicalize roots: resolve symlinks once so later comparisons (which
	// resolve per-path) match (macOS /var -> /private/var, systemd tempdirs…).
	for i, r := range clean {
		if resolved, err := filepath.EvalSymlinks(r); err == nil {
			clean[i] = resolved
		}
	}
	return &Manager{roots: clean, limits: limits}, nil
}

// Roots returns the configured roots (for the UI root picker).
func (m *Manager) Roots() []string { return append([]string(nil), m.roots...) }

// Limits returns the active resource limits.
func (m *Manager) Limits() Limits { return m.limits }

// underRoot reports whether p is root itself or below it.
func underRoot(root, p string) bool {
	if root == string(filepath.Separator) {
		return filepath.IsAbs(p)
	}
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

// Resolve validates a client-supplied absolute path: NUL-free, cleaned,
// symlink-canonicalized, and inside a configured root. The returned path is
// absolute, clean and fully resolved.
func (m *Manager) Resolve(clientPath string) (string, error) {
	if clientPath == "" || strings.ContainsRune(clientPath, 0) {
		return "", ErrInvalidPath
	}
	if !filepath.IsAbs(clientPath) {
		return "", ErrInvalidPath
	}
	p := filepath.Clean(clientPath)

	// Canonicalize first: resolve symlinks on the deepest existing ancestor
	// so the root comparison uses one spelling of the path (macOS
	// /var -> /private/var, systemd RuntimeDirectory symlinks, …). A symlink
	// pointing outside the roots resolves to a path that then fails the
	// containment check below — the escape is rejected.
	existing := p
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			resolved, err = filepath.Abs(resolved)
			if err != nil {
				return "", err
			}
			p = filepath.Clean(resolved + strings.TrimPrefix(p, existing))
			break
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("filemanager: resolve %s: %w", existing, err)
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			break
		}
		existing = parent
	}

	for _, r := range m.roots {
		if underRoot(r, p) {
			return p, nil
		}
	}
	return "", ErrOutsideRoot
}

// ownerIDs extracts uid/gid from a FileInfo where the platform supports it.
func ownerIDs(fi os.FileInfo) (uid, gid int) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid), int(st.Gid)
	}
	return -1, -1
}

// Capture holds everything the undo engine needs to revert an operation.
type Capture struct {
	Path    string
	Content []byte
	Mode    os.FileMode
	UID     int
	GID     int
}

func captureFile(path string, fi os.FileInfo, maxBytes int64) (*Capture, error) {
	if fi.Size() > maxBytes {
		return nil, fmt.Errorf("%w: %d bytes exceeds undo capture limit", ErrTooLarge, fi.Size())
	}
	file, opened, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if !os.SameFile(fi, opened) {
		return nil, ErrInvalidPath
	}
	content, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > maxBytes {
		return nil, ErrTooLarge
	}
	uid, gid := ownerIDs(fi)
	return &Capture{
		Path:    path,
		Content: content,
		Mode:    fi.Mode().Perm(),
		UID:     uid,
		GID:     gid,
	}, nil
}

// modTime helper keeps time formatting decisions in one place.
func modTime(fi os.FileInfo) time.Time { return fi.ModTime().UTC() }
