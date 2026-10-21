package filemanager

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestZipCreateListExtract(t *testing.T) {
	m, root := newTestManager(t)
	src := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(src, []byte("hello archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	zp := filepath.Join(root, "out.zip")
	if err := m.CreateZip(zp, []string{src}); err != nil {
		t.Fatal(err)
	}

	entries, err := m.ArchiveList(zp)
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("list: %v %+v", err, entries)
	}

	dest := filepath.Join(root, "unpacked")
	created, err := m.Extract(zp, dest)
	if err != nil || len(created) != 1 {
		t.Fatalf("extract: %v %v", err, created)
	}
	data, err := os.ReadFile(filepath.Join(dest, "hello.txt"))
	if err != nil || string(data) != "hello archive" {
		t.Fatalf("extracted content: %q err=%v", data, err)
	}
}

func TestZipSlipRejected(t *testing.T) {
	m, root := newTestManager(t)
	zp := filepath.Join(root, "evil.zip")
	f, err := os.Create(zp)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../evil.txt") // classic zip-slip member
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("pwned")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	if _, err := m.Extract(zp, filepath.Join(root, "dest")); err == nil {
		t.Fatal("zip-slip archive extracted without error")
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("zip-slip escaped the destination")
	}
}

func TestExtractFileCountLimit(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxArchiveFiles = 1
	root := t.TempDir()
	m, err := New([]string{root}, limits)
	if err != nil {
		t.Fatal(err)
	}
	zp := filepath.Join(root, "many.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	for _, name := range []string{"one.txt", "two.txt"} {
		w, _ := zw.Create(name)
		w.Write([]byte("x"))
	}
	zw.Close()
	f.Close()

	if _, err := m.Extract(zp, filepath.Join(root, "dest")); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("limit: err = %v, want ErrTooLarge", err)
	}
}
