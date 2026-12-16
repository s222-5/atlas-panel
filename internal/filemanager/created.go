package filemanager

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// CreatedFile identifies a new file and the digest of the bytes written by the
// operation. The digest is captured during the write, not by reading the path
// afterward, when another operation may already have changed it.
type CreatedFile struct {
	Path   string
	SHA256 string
}

// CreatedPaths returns the path list used by the existing filesystem methods.
func CreatedPaths(files []CreatedFile) []string {
	var paths []string
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	return paths
}

// copyCreatedFile never replaces an existing path. Only a complete, closed
// output gets a digest suitable for an undo record.
func copyCreatedFile(path string, mode os.FileMode, src io.Reader) (CreatedFile, int64, error) {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return CreatedFile{}, 0, err
	}
	digest := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, digest), src)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return CreatedFile{}, n, err
	}
	return CreatedFile{Path: path, SHA256: hex.EncodeToString(digest.Sum(nil))}, n, nil
}
