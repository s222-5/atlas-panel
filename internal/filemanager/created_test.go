package filemanager

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func assertCreatedFile(t *testing.T, m *Manager, file CreatedFile, path string, want []byte) {
	t.Helper()
	resolved, err := m.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	if file.Path != resolved || file.SHA256 != fmt.Sprintf("%x", sha256.Sum256(want)) {
		t.Fatalf("creation evidence = %+v, want path %s and digest of %q", file, resolved, want)
	}
	data, err := os.ReadFile(file.Path)
	if err != nil || !bytes.Equal(data, want) {
		t.Fatalf("created content = %q, err=%v, want %q", data, err, want)
	}
}

func TestCopyWithDigests(t *testing.T) {
	m, root := newTestManager(t)
	src := filepath.Join(root, "source")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	contents := map[string][]byte{
		"one.txt":        []byte("first file"),
		"nested/two.txt": []byte("second file"),
		"empty.txt":      nil,
	}
	for name, data := range contents {
		if err := os.WriteFile(filepath.Join(src, name), data, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(root, "copy.txt")
	created, err := m.CopyWithDigest(filepath.Join(src, "one.txt"), dest)
	if err != nil {
		t.Fatal(err)
	}
	assertCreatedFile(t, m, created, dest, contents["one.txt"])

	treeDest := filepath.Join(root, "copied")
	files, err := m.CopyTreeWithDigests(src, treeDest)
	if err != nil || len(files) != len(contents) {
		t.Fatalf("tree copy = %+v, err=%v", files, err)
	}
	for _, file := range files {
		rel, err := filepath.Rel(mustResolveCreated(t, m, treeDest), file.Path)
		if err != nil {
			t.Fatal(err)
		}
		data, ok := contents[filepath.ToSlash(rel)]
		if !ok {
			t.Fatalf("unexpected copied file %s", file.Path)
		}
		assertCreatedFile(t, m, file, filepath.Join(treeDest, rel), data)
	}

	// CopyTree's single-file branch uses the destination directory as well.
	singleDir := filepath.Join(root, "single")
	files, err = m.CopyTreeWithDigests(filepath.Join(src, "one.txt"), singleDir)
	if err != nil || len(files) != 1 {
		t.Fatalf("single-file tree copy = %+v, err=%v", files, err)
	}
	assertCreatedFile(t, m, files[0], filepath.Join(singleDir, "one.txt"), contents["one.txt"])
}

func mustResolveCreated(t *testing.T, m *Manager, path string) string {
	t.Helper()
	resolved, err := m.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

type editAtEOFReader struct {
	reader io.Reader
	edit   func() error
}

func (r *editAtEOFReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err == io.EOF && r.edit != nil {
		if editErr := r.edit(); editErr != nil {
			return n, editErr
		}
		r.edit = nil
	}
	return n, err
}

func TestCreatedDigestRetainsWrittenBytesAfterLaterEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "created.txt")
	src := &editAtEOFReader{
		reader: strings.NewReader("original bytes"),
		edit:   func() error { return os.WriteFile(path, []byte("later edit"), 0o600) },
	}
	created, _, err := copyCreatedFile(path, 0o600, src)
	if err != nil {
		t.Fatal(err)
	}
	if created.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte("original bytes"))) {
		t.Fatalf("creation digest was replaced by later state: %+v", created)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "later edit" {
		t.Fatalf("later edit = %q, err=%v", data, err)
	}
}

func TestFailedCreatedWriteHasNoDigest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial.txt")
	failure := errors.New("source failed")
	src := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(failure))
	created, _, err := copyCreatedFile(path, 0o600, src)
	if !errors.Is(err, failure) || created != (CreatedFile{}) {
		t.Fatalf("failed creation = %+v, err=%v", created, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("incomplete output remained: %v", err)
	}
}

func TestCreateZipWithDigestProtectsExistingDestination(t *testing.T) {
	m, root := newTestManager(t)
	src := filepath.Join(root, "source.txt")
	if err := os.WriteFile(src, []byte("archive payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "archive.zip")
	created, err := m.CreateZipWithDigest(dest, []string{src})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	assertCreatedFile(t, m, created, dest, archive)
	if _, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive))); err != nil {
		t.Fatalf("digest did not describe a complete ZIP: %v", err)
	}

	if err := os.WriteFile(dest, []byte("existing archive changed later"), 0o600); err != nil {
		t.Fatal(err)
	}
	created, err = m.CreateZipWithDigest(dest, []string{src})
	if !errors.Is(err, ErrNameConflict) || created != (CreatedFile{}) {
		t.Fatalf("existing ZIP destination = %+v, err=%v", created, err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "existing archive changed later" {
		t.Fatalf("existing destination changed: %q, err=%v", data, err)
	}
}

func TestCreateZipWithDigestRejectsIncompleteArchive(t *testing.T) {
	m, root := newTestManager(t)
	src := filepath.Join(root, "source.txt")
	if err := os.WriteFile(src, []byte("first source"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "incomplete.zip")
	created, err := m.CreateZipWithDigest(dest, []string{src, filepath.Join(root, "missing.txt")})
	if !os.IsNotExist(err) || created != (CreatedFile{}) {
		t.Fatalf("incomplete ZIP = %+v, err=%v", created, err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("incomplete ZIP remained: %v", err)
	}
}

func TestExtractMembersWithDigests(t *testing.T) {
	contents := map[string][]byte{
		"one.txt":        []byte("first member"),
		"nested/two.txt": []byte("second member"),
		"empty.txt":      nil,
	}
	for _, format := range []string{"zip", "tar", "tar.gz"} {
		for _, selected := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/selected=%t", format, selected), func(t *testing.T) {
				m, root := newTestManager(t)
				archive := filepath.Join(root, "input."+format)
				writeDigestArchive(t, archive, format, contents)
				var members []string
				wantCount := len(contents)
				if selected {
					members = []string{"nested/two.txt", "empty.txt"}
					wantCount = len(members)
				}
				dest := filepath.Join(root, "extracted")
				files, err := m.ExtractMembersWithDigests(archive, dest, members)
				if err != nil || len(files) != wantCount {
					t.Fatalf("extract = %+v, err=%v, want %d files", files, err, wantCount)
				}
				seen := make(map[string]bool)
				for _, file := range files {
					rel, err := filepath.Rel(mustResolveCreated(t, m, dest), file.Path)
					if err != nil {
						t.Fatal(err)
					}
					name := filepath.ToSlash(rel)
					data, ok := contents[name]
					if !ok || seen[name] || selected && name == "one.txt" {
						t.Fatalf("unexpected extracted file %s", file.Path)
					}
					seen[name] = true
					assertCreatedFile(t, m, file, filepath.Join(dest, rel), data)
				}
				if selected {
					if _, err := os.Stat(filepath.Join(dest, "one.txt")); !os.IsNotExist(err) {
						t.Fatalf("unselected member exists: %v", err)
					}
				}
			})
		}
	}
}

func writeDigestArchive(t *testing.T, path, format string, contents map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if format == "zip" {
		zw := zip.NewWriter(f)
		for _, name := range []string{"one.txt", "nested/two.txt", "empty.txt"} {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(contents[name]); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	var w io.Writer = f
	if format == "tar.gz" {
		gz := gzip.NewWriter(f)
		defer func() {
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
		}()
		w = gz
	}
	tw := tar.NewWriter(w)
	for _, name := range []string{"one.txt", "nested/two.txt", "empty.txt"} {
		data := contents[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
}
