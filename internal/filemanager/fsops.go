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

// TrashName is the name of the trash box folder inside a managed root.
const TrashName = ".atlas-trash"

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
		// The trash box is not part of the regular listing.
		if de.Name() == TrashName && m.isTrashParent(p) {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue // raced away; skip
		}
		entries = append(entries, newEntry(filepath.Join(p, de.Name()), fi))
	}
	sortEntries(entries, by, order)
	return entries, nil
}

// isTrashParent reports whether dir directly holds the trash box folder.
func (m *Manager) isTrashParent(dir string) bool {
	for _, r := range m.roots {
		if dir == r {
			return true
		}
	}
	return false
}

// ListTrash returns the entries of the trash box (§8.2 çöp kutusu).
func (m *Manager) ListTrash() ([]Entry, error) {
	trash := m.TrashDir()
	des, err := os.ReadDir(trash)
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil
		}
		return nil, err
	}
	entries := make([]Entry, 0, len(des))
	for _, de := range des {
		fi, err := de.Info()
		if err != nil {
			continue
		}
		entries = append(entries, newEntry(filepath.Join(trash, de.Name()), fi))
	}
	sortEntries(entries, "name", "asc")
	return entries, nil
}

// TreeNode is one node of the folder tree (§8.2).
type TreeNode struct {
	Name     string      `json:"name"`
	Path     string      `json:"path"`
	IsDir    bool        `json:"is_dir"`
	Children []*TreeNode `json:"children,omitempty"`
}

// Tree returns the folder tree under root, limited to maxDepth levels and
// maxEntries nodes (the UI expands it lazily).
func (m *Manager) Tree(root string, maxDepth, maxEntries int) ([]*TreeNode, error) {
	p, err := m.Resolve(root)
	if err != nil {
		return nil, err
	}
	if maxDepth <= 0 {
		maxDepth = 3
	}
	if maxEntries <= 0 {
		maxEntries = 2000
	}
	count := 0
	var walk func(dir string, depth int) []*TreeNode
	walk = func(dir string, depth int) []*TreeNode {
		if depth > maxDepth || count >= maxEntries {
			return nil
		}
		des, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		var out []*TreeNode
		for _, de := range des {
			if count >= maxEntries {
				break
			}
			if de.IsDir() {
				count++
				node := &TreeNode{
					Name:  de.Name(),
					Path:  filepath.Join(dir, de.Name()),
					IsDir: true,
				}
				if depth < maxDepth {
					node.Children = walk(node.Path, depth+1)
				}
				out = append(out, node)
			}
		}
		return out
	}
	return walk(p, 1), nil
}

// TrashDir returns the directory where deleted files are moved (the trash
// box, §8.2). It lives inside the managed roots so the file manager can
// still show and restore it.
func (m *Manager) TrashDir() string {
	for _, r := range m.roots {
		return filepath.Join(r, TrashName)
	}
	return filepath.Join(string(filepath.Separator), TrashName)
}

// Trash moves a path into the trash box and returns the new trash path.
// Directories are moved as a whole.
func (m *Manager) Trash(path string) (string, error) {
	p, err := m.Resolve(path)
	if err != nil {
		return "", err
	}
	trash := m.TrashDir()
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return "", err
	}
	base := filepath.Base(p)
	target := filepath.Join(trash, base)
	if _, err := os.Stat(target); err == nil {
		// Keep the trash entries unique.
		for i := 1; i < 1000; i++ {
			cand := filepath.Join(trash, fmt.Sprintf("%s.%d", base, i))
			if _, err := os.Stat(cand); os.IsNotExist(err) {
				target = cand
				break
			}
		}
	}
	if err := os.Rename(p, target); err != nil {
		return "", err
	}
	return target, nil
}

// Restore moves a path back out of the trash box.
func (m *Manager) Restore(trashPath, destDir string) (string, error) {
	src, err := m.Resolve(trashPath)
	if err != nil {
		return "", err
	}
	dst, err := m.Resolve(destDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dst, filepath.Base(src))
	if _, err := os.Stat(target); err == nil {
		for i := 1; i < 1000; i++ {
			cand := filepath.Join(dst, fmt.Sprintf("%s.%d", filepath.Base(src), i))
			if _, err := os.Stat(cand); os.IsNotExist(err) {
				target = cand
				break
			}
		}
	}
	if err := os.Rename(src, target); err != nil {
		return "", err
	}
	return target, nil
}

// EmptyTrash removes every entry of the trash box and returns the number of
// removed entries.
func (m *Manager) EmptyTrash() (int, error) {
	trash := m.TrashDir()
	des, err := os.ReadDir(trash)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, de := range des {
		if err := os.RemoveAll(filepath.Join(trash, de.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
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
