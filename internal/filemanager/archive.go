package filemanager

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ArchiveEntry describes one member of an archive (§8.2 virtual browsing).
type ArchiveEntry struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	IsDir bool   `json:"is_dir"`
}

func lowerPath(p string) string { return strings.ToLower(p) }

func isZip(p string) bool { return strings.HasSuffix(lowerPath(p), ".zip") }

func isTarFamily(p string) bool {
	l := lowerPath(p)
	return strings.HasSuffix(l, ".tar") || strings.HasSuffix(l, ".tar.gz") || strings.HasSuffix(l, ".tgz")
}

// safeArchiveName validates an archive member name: no ".." elements, no NUL,
// relative only; returns the cleaned slash path or an error.
func safeArchiveName(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) {
		return "", ErrInvalidPath
	}
	name = strings.ReplaceAll(name, "\\", "/")
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", ErrOutsideRoot
		}
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(clean) {
		return "", ErrOutsideRoot
	}
	return clean, nil
}

// underDir reports whether cleaned is dir itself or below it.
func underDir(dir, cleaned string) bool {
	return cleaned == dir || strings.HasPrefix(cleaned, dir+string(filepath.Separator))
}

// ArchiveList lists a zip or tar/tar.gz archive's members (capped).
func (m *Manager) ArchiveList(path string) ([]ArchiveEntry, error) {
	p, err := m.Resolve(path)
	if err != nil {
		return nil, err
	}
	if isZip(p) {
		zr, err := zip.OpenReader(p)
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		out := make([]ArchiveEntry, 0, len(zr.File))
		for _, f := range zr.File {
			if len(out) >= m.limits.MaxArchiveFiles {
				break
			}
			out = append(out, ArchiveEntry{Name: f.Name, Size: int64(f.UncompressedSize64), IsDir: f.FileInfo().IsDir()})
		}
		return out, nil
	}
	if isTarFamily(p) {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		var r io.Reader = f
		if strings.HasSuffix(lowerPath(p), ".gz") || strings.HasSuffix(lowerPath(p), ".tgz") {
			gz, err := gzip.NewReader(f)
			if err != nil {
				return nil, err
			}
			defer gz.Close()
			r = gz
		}
		tr := tar.NewReader(r)
		var out []ArchiveEntry
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if len(out) >= m.limits.MaxArchiveFiles {
				break
			}
			out = append(out, ArchiveEntry{
				Name:  hdr.Name,
				Size:  hdr.Size,
				IsDir: hdr.Typeflag == tar.TypeDir,
			})
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: unsupported archive format", ErrInvalidPath)
}

// CreateZip compresses the given source files into destPath (zip only; the
// design doc's tar family is for browsing, zip is the created format).
// Symlinks are skipped; totals respect the configured limits.
func (m *Manager) CreateZip(destPath string, srcPaths []string) error {
	_, err := m.CreateZipWithDigest(destPath, srcPaths)
	return err
}

// CreateZipWithDigest retains the digest of the complete archive stream,
// including its directory, and never overwrites an existing destination.
func (m *Manager) CreateZipWithDigest(destPath string, srcPaths []string) (CreatedFile, error) {
	dst, err := m.Resolve(destPath)
	if err != nil {
		return CreatedFile{}, err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		if os.IsExist(err) {
			return CreatedFile{}, fmt.Errorf("%w: destination exists: %s", ErrNameConflict, dst)
		}
		return CreatedFile{}, err
	}
	complete := false
	defer func() {
		_ = out.Close()
		if !complete {
			_ = os.Remove(dst)
		}
	}()
	digest := sha256.New()
	zw := zip.NewWriter(io.MultiWriter(out, digest))
	defer zw.Close()
	count := 0
	var total int64
	for _, src := range srcPaths {
		p, err := m.Resolve(src)
		if err != nil {
			return CreatedFile{}, err
		}
		err = filepath.Walk(p, func(path string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if fi.Mode()&os.ModeSymlink != 0 || fi.IsDir() {
				return nil
			}
			if count >= m.limits.MaxArchiveFiles || total+fi.Size() > m.limits.MaxArchiveBytes {
				return fmt.Errorf("%w: archive limits exceeded", ErrTooLarge)
			}
			name := fi.Name()
			w, err := zw.Create(name)
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			n, err := io.Copy(w, f)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return err
			}
			total += n
			count++
			return nil
		})
		if err != nil {
			return CreatedFile{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return CreatedFile{}, err
	}
	if err := out.Close(); err != nil {
		return CreatedFile{}, err
	}
	complete = true
	return CreatedFile{Path: dst, SHA256: hex.EncodeToString(digest.Sum(nil))}, nil
}
