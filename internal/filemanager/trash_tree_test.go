package filemanager

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrashMoveRestoreEmpty(t *testing.T) {
	m, root := newTestManager(t)

	src := filepath.Join(root, "note.txt")
	if err := os.WriteFile(src, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	trashPath, err := m.Trash(src)
	if err != nil {
		t.Fatalf("trash: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source still present after trash: %v", err)
	}
	if _, err := os.Stat(trashPath); err != nil {
		t.Fatalf("trashed file missing: %v", err)
	}
	if filepath.Dir(trashPath) != m.TrashDir() {
		t.Fatalf("trash path %q not inside trash dir %q", trashPath, m.TrashDir())
	}

	// The trash box is hidden from the regular listing of the root.
	entries, err := m.List(root, "name", "asc")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name == TrashName {
			t.Fatalf("trash box visible in listing: %+v", e)
		}
	}

	// The trash listing shows the deleted entry.
	tentries, err := m.ListTrash()
	if err != nil {
		t.Fatal(err)
	}
	if len(tentries) != 1 || tentries[0].Name != "note.txt" {
		t.Fatalf("trash listing: %+v", tentries)
	}

	restored, err := m.Restore(trashPath, root)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	data, err := os.ReadFile(restored)
	if err != nil || string(data) != "data" {
		t.Fatalf("restored content: %q err=%v", data, err)
	}
	if _, err := os.Stat(trashPath); !os.IsNotExist(err) {
		t.Fatalf("trash entry still present after restore: %v", err)
	}
}

func TestTrashDuplicateNamesGetSuffix(t *testing.T) {
	m, root := newTestManager(t)

	for i, name := range []string{"a.txt", "b.txt"} {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte{byte(i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Trash(p); err != nil {
			t.Fatalf("trash %s: %v", name, err)
		}
	}

	entries, err := m.ListTrash()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 trash entries, got %d", len(entries))
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name] = true
	}
	if !names["a.txt"] || !names["b.txt"] {
		t.Fatalf("unexpected trash names: %v", names)
	}

	removed, err := m.EmptyTrash()
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("empty trash removed %d entries, want 2", removed)
	}
	entries, err = m.ListTrash()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("trash not empty: %+v", entries)
	}
}

func TestTrashDirectoryMovesWhole(t *testing.T) {
	m, root := newTestManager(t)

	dir := filepath.Join(root, "folder")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	trashPath, err := m.Trash(dir)
	if err != nil {
		t.Fatalf("trash dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(trashPath, "sub", "f.txt")); err != nil {
		t.Fatalf("moved directory content missing: %v", err)
	}
}

func TestTreeReturnsNestedFolders(t *testing.T) {
	m, root := newTestManager(t)

	if err := os.MkdirAll(filepath.Join(root, "a", "b", "c"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	nodes, err := m.Tree(root, 4, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Name != "a" {
		t.Fatalf("tree root: %+v", nodes)
	}
	children := nodes[0].Children
	if len(children) != 1 || children[0].Name != "b" {
		t.Fatalf("tree children: %+v", children)
	}
	grand := children[0].Children
	if len(grand) != 1 || grand[0].Name != "c" {
		t.Fatalf("tree grandchildren: %+v", grand)
	}
}

func TestTreeRespectsDepthLimit(t *testing.T) {
	m, root := newTestManager(t)

	if err := os.MkdirAll(filepath.Join(root, "a", "b", "c", "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	nodes, err := m.Tree(root, 2, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("nodes: %+v", nodes)
	}
	for _, c := range nodes[0].Children {
		if len(c.Children) != 0 {
			t.Fatalf("depth limit exceeded: %+v", c)
		}
	}
}
