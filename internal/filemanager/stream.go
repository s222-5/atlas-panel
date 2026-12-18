package filemanager

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ConflictPolicy decides what happens when the upload destination already
// exists (design doc §8.3: üzerine yaz / yeniden adlandır / atla).
type ConflictPolicy string

const (
	// ConflictOverwrite replaces the existing file.
	ConflictOverwrite ConflictPolicy = "overwrite"
	// ConflictRename writes to "name (1).ext" and keeps the original.
	ConflictRename ConflictPolicy = "rename"
	// ConflictSkip leaves the existing file untouched.
	ConflictSkip ConflictPolicy = "skip"
)

// ParseConflictPolicy maps a client string to a policy (default: overwrite).
func ParseConflictPolicy(s string) ConflictPolicy {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(ConflictRename):
		return ConflictRename
	case string(ConflictSkip):
		return ConflictSkip
	default:
		return ConflictOverwrite
	}
}

// SafeRelativePath validates a client-supplied relative path (used by folder
// uploads): no absolute paths, no "..", no NUL. Returns the cleaned path.
func SafeRelativePath(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", nil
	}
	if strings.ContainsRune(rel, 0) {
		return "", ErrInvalidPath
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(rel, "/") {
		return "", ErrOutsideRoot
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." {
			return "", ErrOutsideRoot
		}
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrOutsideRoot
	}
	return clean, nil
}

// ResolveConflict applies the policy to an existing destination. It returns
// the path to write to and whether the operation must be skipped.
func (m *Manager) ResolveConflict(path string, policy ConflictPolicy) (string, bool, error) {
	p, err := m.Resolve(path)
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(p); err != nil {
		if os.IsNotExist(err) {
			return p, false, nil
		}
		return "", false, err
	}
	switch policy {
	case ConflictSkip:
		return p, true, nil
	case ConflictRename:
		dir := filepath.Dir(p)
		ext := filepath.Ext(p)
		base := strings.TrimSuffix(filepath.Base(p), ext)
		for i := 1; i < 1000; i++ {
			cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
			if _, err := os.Stat(cand); os.IsNotExist(err) {
				return cand, false, nil
			}
		}
		return "", false, fmt.Errorf("%w: too many name conflicts", ErrInvalidPath)
	default:
		return p, false, nil
	}
}

// WriteStream atomically writes the content of r into path. When the file
// already existed and capture is true, its original content/mode/owner is
// returned for undo. When capture is false the original is not captured and
// the operation is not reversible (used for files above the capture limit).
func (m *Manager) WriteStream(path string, r io.Reader, capture bool) (created bool, original *Capture, err error) {
	p, err := m.Resolve(path)
	if err != nil {
		return false, nil, err
	}
	fi, statErr := os.Stat(p)
	exists := statErr == nil
	if exists && fi.IsDir() {
		return false, nil, ErrInvalidPath
	}
	if exists && capture {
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
	if _, err := io.Copy(tmp, r); err != nil {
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

// FinalizeUpload moves a staged upload into the managed roots: it validates
// the destination, applies the conflict policy, writes the file atomically
// and returns the final path plus whether it was skipped (policy "skip").
//
// When relPath is set (folder uploads) the relative directory is created
// inside dir. The created file list is returned so the server can record
// undo entries per file.
func (m *Manager) FinalizeUpload(dir, name, relPath string, src io.Reader,
	conflict ConflictPolicy, capture bool) (finalPath string, created bool,
	original *Capture, skipped bool, err error) {

	cleanName := filepath.Base(strings.TrimSpace(name))
	if cleanName == "" || cleanName == "." || cleanName == ".." {
		return "", false, nil, false, ErrInvalidPath
	}
	rel, err := SafeRelativePath(relPath)
	if err != nil {
		return "", false, nil, false, err
	}
	destDir := dir
	if rel != "" {
		destDir = filepath.Join(dir, rel)
	}
	resolvedDir, err := m.Resolve(destDir)
	if err != nil {
		return "", false, nil, false, err
	}
	if err := os.MkdirAll(resolvedDir, 0o755); err != nil {
		return "", false, nil, false, err
	}
	target, skip, err := m.ResolveConflict(filepath.Join(resolvedDir, cleanName), conflict)
	if err != nil {
		return "", false, nil, false, err
	}
	if skip {
		return target, false, nil, true, nil
	}
	created, original, err = m.WriteStream(target, src, capture)
	if err != nil {
		return "", false, nil, false, err
	}
	return target, created, original, false, nil
}

// CopyTree recursively copies a directory (or a single file) into dstDir,
// preserving the relative layout. Symlinks are skipped. Returns the list of
// created paths (for per-file undo records).
func (m *Manager) CopyTree(srcPath, dstDir string) ([]string, error) {
	created, err := m.CopyTreeWithDigests(srcPath, dstDir)
	return CreatedPaths(created), err
}

// CopyTreeWithDigests retains a digest for every file written by the copy.
func (m *Manager) CopyTreeWithDigests(srcPath, dstDir string) ([]CreatedFile, error) {
	src, err := m.Resolve(srcPath)
	if err != nil {
		return nil, err
	}
	dst, err := m.Resolve(dstDir)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		target := filepath.Join(dst, filepath.Base(src))
		created, err := m.copyFile(src, target, fi)
		if err != nil {
			return nil, err
		}
		return []CreatedFile{created}, nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	var created []CreatedFile
	var total int64
	err = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil // never follow/copy links
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if !underDir(dst, target) {
			return fmt.Errorf("filemanager: copy escapes destination")
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if total+info.Size() > m.limits.MaxCopyBytes {
			return fmt.Errorf("%w: copy exceeds limit", ErrTooLarge)
		}
		file, err := m.copyFile(path, target, info)
		if err != nil {
			return err
		}
		total += info.Size()
		created = append(created, file)
		return nil
	})
	if err != nil {
		for _, file := range created {
			_ = os.Remove(file.Path)
		}
		return nil, err
	}
	return created, nil
}

// copyFile copies a regular file with the given mode.
func (m *Manager) copyFile(src, dst string, fi os.FileInfo) (CreatedFile, error) {
	in, err := os.Open(src)
	if err != nil {
		return CreatedFile{}, err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return CreatedFile{}, err
	}
	created, _, err := copyCreatedFile(dst, fi.Mode().Perm(), in)
	return created, err
}

// WriteFile is a convenience wrapper writing a byte slice.
func (m *Manager) WriteFile(path string, data []byte, capture bool) (bool, *Capture, error) {
	return m.WriteStream(path, bytes.NewReader(data), capture)
}

// Open resolves clientPath against allowed roots, opens the underlying file,
// and ensures it is a regular file. The caller is responsible for closing the
// returned *os.File.
func (m *Manager) Open(clientPath string) (*os.File, os.FileInfo, error) {
	p, err := m.Resolve(clientPath)
	if err != nil {
		return nil, nil, err
	}
	return openRegular(p)
}

func openRegular(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, ErrInvalidPath
	}
	return f, info, nil
}
