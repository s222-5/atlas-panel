package filemanager

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// WriteZipStream streams a zip archive of the given sources into w without
// buffering the whole archive in memory (design doc §8.3: "klasör indirilirken
// sunucu akış halinde sıkıştırır"). Symlinks are skipped; file count and
// uncompressed size respect the configured limits. It returns the number of
// archived files and the total uncompressed byte count.
func (m *Manager) WriteZipStream(w io.Writer, srcPaths []string) (int, int64, error) {
	zw := zip.NewWriter(w)
	count := 0
	var total int64

	addTree := func(root, base string) error {
		return filepath.Walk(root, func(path string, fi os.FileInfo, err error) error {
			if err != nil {
				return nil // unreadable branch: skip
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			if count >= m.limits.MaxArchiveFiles {
				return fmt.Errorf("%w: archive limits exceeded", ErrTooLarge)
			}
			if total+fi.Size() > m.limits.MaxArchiveBytes {
				return fmt.Errorf("%w: archive limits exceeded", ErrTooLarge)
			}
			rel, err := filepath.Rel(base, path)
			if err != nil {
				return nil
			}
			name := filepath.ToSlash(rel)
			if fi.IsDir() {
				if name == "." {
					return nil
				}
				_, err := zw.Create(name + "/")
				return err
			}
			hdr, err := zw.Create(name)
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			n, err := io.Copy(hdr, f)
			f.Close()
			if err != nil {
				return err
			}
			total += n
			count++
			return nil
		})
	}

	for _, src := range srcPaths {
		p, err := m.Resolve(src)
		if err != nil {
			zw.Close()
			return count, total, err
		}
		fi, err := os.Stat(p)
		if err != nil {
			zw.Close()
			return count, total, err
		}
		base := filepath.Dir(p)
		if !fi.IsDir() {
			base = filepath.Dir(p)
		}
		if err := addTree(p, base); err != nil {
			zw.Close()
			return count, total, err
		}
	}
	if err := zw.Close(); err != nil {
		return count, total, err
	}
	return count, total, nil
}

// ZipFileName derives a download name for a streamed archive.
func ZipFileName(paths []string) string {
	if len(paths) == 0 {
		return "download.zip"
	}
	base := filepath.Base(strings.TrimSuffix(paths[0], string(filepath.Separator)))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "download.zip"
	}
	return base + ".zip"
}
