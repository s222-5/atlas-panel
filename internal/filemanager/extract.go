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

// ExtractMembers unpacks only the given members of an archive into destDir and
// returns the created file paths. An empty member list extracts everything.
func (m *Manager) ExtractMembers(archivePath, destDir string, members []string) ([]string, error) {
	if len(members) == 0 {
		return m.Extract(archivePath, destDir)
	}
	wanted := make(map[string]bool, len(members))
	for _, mem := range members {
		name, err := safeArchiveName(mem)
		if err != nil {
			return nil, fmt.Errorf("archive member %q rejected: %w", mem, err)
		}
		wanted[name] = true
	}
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
		return m.extractZipMembers(src, dst, wanted)
	case isTarFamily(src):
		return m.extractTarMembers(src, dst, wanted)
	}
	return nil, fmt.Errorf("%w: unsupported archive format", ErrInvalidPath)
}

// extractZipMembers unpacks the selected zip members.
func (m *Manager) extractZipMembers(src, dst string, wanted map[string]bool) ([]string, error) {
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
		if !wanted[name] {
			continue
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

// extractTarMembers unpacks the selected tar members.
func (m *Manager) extractTarMembers(src, dst string, wanted map[string]bool) ([]string, error) {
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
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return nil, fmt.Errorf("archive entry %q is a link (rejected)", hdr.Name)
		}
		name, err := safeArchiveName(hdr.Name)
		if err != nil {
			return nil, fmt.Errorf("archive entry %q rejected: %w", hdr.Name, err)
		}
		if !wanted[name] {
			continue
		}
		target := filepath.Join(dst, name)
		if !underDir(dst, target) {
			return nil, fmt.Errorf("archive entry %q escapes destination", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
			continue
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
