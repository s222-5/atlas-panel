package filemanager

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Extract unpacks a zip or tar/tar.gz into destDir and returns the created
// file paths (for per-file undo records). Zip-slip, symlink members, nested
// depth, file count and uncompressed size are all enforced (§8.2/§12).
// Encrypted archives return ErrEncrypted (the stdlib cannot decrypt).
func (m *Manager) Extract(archivePath, destDir string) ([]string, error) {
	src, err := m.Resolve(archivePath)
	if err != nil {
		return nil, err
	}
	dst, err := m.Resolve(destDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	switch {
	case isZip(src):
		return m.extractZip(src, dst)
	case isTarFamily(src):
		return m.extractTar(src, dst)
	}
	return nil, fmt.Errorf("%w: unsupported archive format", ErrInvalidPath)
}

func (m *Manager) extractZip(src, dst string) ([]string, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var created []string
	var total int64
	for _, f := range zr.File {
		if f.Flags&0x1 != 0 {
			return nil, ErrEncrypted
		}
		name, err := safeArchiveName(f.Name)
		if err != nil {
			return nil, fmt.Errorf("archive entry %q rejected: %w", f.Name, err)
		}
		if strings.Count(name, string(filepath.Separator)) > m.limits.MaxArchiveDepth {
			return nil, fmt.Errorf("%w: archive entry %q too deep", ErrTooLarge, f.Name)
		}
		target := filepath.Join(dst, name)
		if !underDir(dst, target) {
			return nil, fmt.Errorf("archive entry %q escapes destination", f.Name)
		}
		if len(created) >= m.limits.MaxArchiveFiles {
			return nil, fmt.Errorf("%w: too many archive entries", ErrTooLarge)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		if total+int64(f.UncompressedSize64) > m.limits.MaxArchiveBytes {
			return nil, fmt.Errorf("%w: archive uncompressed size exceeds limit", ErrTooLarge)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			rc.Close()
			return nil, err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			rc.Close()
			return nil, err
		}
		n, err := io.Copy(out, io.LimitReader(rc, m.limits.MaxArchiveBytes-total))
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		total += n
		created = append(created, target)
	}
	return created, nil
}

func (m *Manager) extractTar(src, dst string) ([]string, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(lowerPath(src), ".gz") || strings.HasSuffix(lowerPath(src), ".tgz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	}
	tr := tar.NewReader(r)
	var created []string
	var total int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch hdr.Typeflag {
		case tar.TypeSymlink, tar.TypeLink:
			return nil, fmt.Errorf("archive entry %q is a link (rejected)", hdr.Name)
		case tar.TypeDir:
			name, err := safeArchiveName(hdr.Name)
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(filepath.Join(dst, name), 0o755); err != nil {
				return nil, err
			}
			continue
		case tar.TypeReg:
			// handled below
		default:
			continue
		}
		name, err := safeArchiveName(hdr.Name)
		if err != nil {
			return nil, fmt.Errorf("archive entry %q rejected: %w", hdr.Name, err)
		}
		target := filepath.Join(dst, name)
		if !underDir(dst, target) {
			return nil, fmt.Errorf("archive entry %q escapes destination", hdr.Name)
		}
		if len(created) >= m.limits.MaxArchiveFiles || total+hdr.Size > m.limits.MaxArchiveBytes {
			return nil, fmt.Errorf("%w: archive limits exceeded", ErrTooLarge)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return nil, err
		}
		n, err := io.Copy(out, io.LimitReader(tr, m.limits.MaxArchiveBytes-total))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		total += n
		created = append(created, target)
	}
	return created, nil
}
