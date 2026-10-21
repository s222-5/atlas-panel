package filemanager

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	m, err := New([]string{root}, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return m, root
}

func TestResolveRejectsTraversal(t *testing.T) {
	m, root := newTestManager(t)

	// ".." components are cleaned before the root check; the cleaned path
	// lands outside the root and must be rejected.
	if _, err := m.Resolve(filepath.Join(root, "..", "escape.txt")); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("traversal: err = %v, want ErrOutsideRoot", err)
	}
	if _, err := m.Resolve("relative/path"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("relative: err = %v, want ErrInvalidPath", err)
	}
	if _, err := m.Resolve("/tmp/a\x00b"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("NUL: err = %v, want ErrInvalidPath", err)
	}
	if _, err := m.Resolve(filepath.Join(root, "sub", "..", "inside.txt")); err != nil {
		t.Fatalf("inside root after clean: %v", err)
	}
}

func TestResolveRejectsSymlinkEscape(t *testing.T) {
	m, root := newTestManager(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := m.Resolve(filepath.Join(link, "secret.txt")); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("symlink escape: err = %v, want ErrOutsideRoot", err)
	}
}

func TestWriteReadDeleteCapture(t *testing.T) {
	m, root := newTestManager(t)
	p := filepath.Join(root, "note.txt")

	created, orig, err := m.Write(p, []byte("v1"))
	if err != nil {
		t.Fatal(err)
	}
	if !created || orig != nil {
		t.Fatalf("first write: created=%v orig=%v", created, orig)
	}

	data, partial, err := m.Read(p, 1024)
	if err != nil || partial || string(data) != "v1" {
		t.Fatalf("read: %q partial=%v err=%v", data, partial, err)
	}

	created, orig, err = m.Write(p, []byte("v2"))
	if err != nil {
		t.Fatal(err)
	}
	if created || orig == nil || string(orig.Content) != "v1" {
		t.Fatalf("second write: created=%v orig=%v", created, orig)
	}

	cap, err := m.Delete(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(cap.Content) != "v2" {
		t.Fatalf("delete capture = %q", cap.Content)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("file still exists after delete")
	}
}

func TestDeleteDirRules(t *testing.T) {
	m, root := newTestManager(t)
	d := filepath.Join(root, "d")
	if err := m.Mkdir(d); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Delete(d); err != nil {
		t.Fatalf("empty dir delete: %v", err)
	}
	if err := m.Mkdir(d); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Delete(d); !errors.Is(err, ErrNotEmptyDir) {
		t.Fatalf("non-empty dir: err = %v, want ErrNotEmptyDir", err)
	}
}

func TestCopyRenameChmodSearch(t *testing.T) {
	m, root := newTestManager(t)
	src := filepath.Join(root, "a.txt")
	if err := os.WriteFile(src, []byte("abc"), 0o640); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "b.txt")
	if err := m.Copy(src, dst); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(root, "c.txt")
	if err := m.Rename(dst, renamed); err != nil {
		t.Fatal(err)
	}
	if err := m.Chmod(renamed, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := m.Stat(renamed)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode != "0600" {
		t.Fatalf("mode = %s, want 0600", st.Mode)
	}
	if err := os.WriteFile(filepath.Join(root, "findme.log"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	hits, err := m.Search(root, "FINDME", 3)
	if err != nil || len(hits) != 1 {
		t.Fatalf("search: %v hits=%v", err, hits)
	}
}
