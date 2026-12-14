package filemanager

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Mkdir creates a single directory (parents must exist).
func (m *Manager) Mkdir(path string) error {
	p, err := m.Resolve(path)
	if err != nil {
		return err
	}
	return os.Mkdir(p, 0o755)
}

// Rename moves/renames a path (works for files and directories on one fs).
func (m *Manager) Rename(from, to string) error {
	src, err := m.Resolve(from)
	if err != nil {
		return err
	}
	dst, err := m.Resolve(to)
	if err != nil {
		return err
	}
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("filemanager: destination exists: %s", dst)
	}
	return os.Rename(src, dst)
}

// Copy copies a single file.
func (m *Manager) Copy(from, to string) error {
	_, err := m.CopyWithDigest(from, to)
	return err
}

// CopyWithDigest copies a single file and retains the digest of the written
// bytes so later edits can be detected before undoing the copy.
func (m *Manager) CopyWithDigest(from, to string) (CreatedFile, error) {
	src, err := m.Resolve(from)
	if err != nil {
		return CreatedFile{}, err
	}
	dst, err := m.Resolve(to)
	if err != nil {
		return CreatedFile{}, err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return CreatedFile{}, err
	}
	if fi.IsDir() {
		return CreatedFile{}, fmt.Errorf("%w: directory copy is not supported yet", ErrInvalidPath)
	}
	if fi.Size() > m.limits.MaxCopyBytes {
		return CreatedFile{}, fmt.Errorf("%w: %d bytes exceeds copy limit", ErrTooLarge, fi.Size())
	}
	in, err := os.Open(src)
	if err != nil {
		return CreatedFile{}, err
	}
	defer in.Close()
	created, _, err := copyCreatedFile(dst, fi.Mode().Perm(), in)
	return created, err
}

// Delete removes a file, capturing its content for undo. Directories are only
// removable when empty (recursive delete + undo lands in a later phase).
func (m *Manager) Delete(path string) (*Capture, error) {
	p, err := m.Resolve(path)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		des, err := os.ReadDir(p)
		if err != nil {
			return nil, err
		}
		if len(des) > 0 {
			return nil, ErrNotEmptyDir
		}
		return nil, os.Remove(p)
	}
	cap, err := captureFile(p, fi, m.limits.MaxUndoFileBytes)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(p); err != nil {
		return nil, err
	}
	return cap, nil
}

// Chmod sets permission bits (the caller records undo/audit).
func (m *Manager) Chmod(path string, mode os.FileMode) error {
	p, err := m.Resolve(path)
	if err != nil {
		return err
	}
	return os.Chmod(p, mode.Perm())
}

// Chown changes ownership; the OS decides whether the panel user may.
func (m *Manager) Chown(path string, uid, gid int) error {
	p, err := m.Resolve(path)
	if err != nil {
		return err
	}
	return os.Chown(p, uid, gid)
}

// Search walks a directory tree (bounded) and returns entries whose names
// contain the query, case-insensitively.
func (m *Manager) Search(rootPath, query string, maxDepth int) ([]Entry, error) {
	p, err := m.Resolve(rootPath)
	if err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil, ErrInvalidPath
	}
	if maxDepth <= 0 {
		maxDepth = 6
	}
	var out []Entry
	err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable branch: skip
		}
		rel, _ := filepath.Rel(p, path)
		depth := strings.Count(rel, string(filepath.Separator)) + 1
		if d.IsDir() {
			if depth > maxDepth {
				return fs.SkipDir
			}
			return nil
		}
		if len(out) >= m.limits.MaxSearchResults {
			return fs.SkipAll
		}
		if strings.Contains(strings.ToLower(d.Name()), query) {
			if fi, err := d.Info(); err == nil {
				out = append(out, newEntry(path, fi))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortEntries(out, "name", "asc")
	return out, nil
}
