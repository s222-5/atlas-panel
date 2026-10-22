package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// TestFilesTreeListsNestedFolders checks the folder tree endpoint (§8.2).
func TestFilesTreeListsNestedFolders(t *testing.T) {
	env := newFilesTestEnv(t)

	if err := os.MkdirAll(filepath.Join(env.root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodGet,
		"/api/files/tree?path="+env.realRoot()+"&depth=3", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tree: got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	raw, ok := body["tree"].([]any)
	if !ok || len(raw) != 1 {
		t.Fatalf("tree payload: %+v", body)
	}
	node, ok := raw[0].(map[string]any)
	if !ok || node["name"] != "a" {
		t.Fatalf("tree root node: %+v", raw[0])
	}
	kids, ok := node["children"].([]any)
	if !ok || len(kids) != 1 {
		t.Fatalf("tree children: %+v", node["children"])
	}
}

// TestFilesTrashFlowMoveListRestoreEmpty covers the trash box lifecycle
// (§8.2 çöp kutusu).
func TestFilesTrashFlowMoveListRestoreEmpty(t *testing.T) {
	env := newFilesTestEnv(t)

	env.write(t, filepath.Join(env.root, "note.txt"), "hello trash")

	// 1. Move the file into the trash box.
	body, _ := json.Marshal(map[string]string{"path": filepath.Join(env.root, "note.txt")})
	resp := env.authed(t, http.MethodPost, "/api/files/trash", string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trash: got %d", resp.StatusCode)
	}
	out := readBody(t, resp)
	trashPath, _ := out["trash_path"].(string)
	if trashPath == "" {
		t.Fatalf("trash response: %+v", out)
	}
	if _, err := os.Stat(filepath.Join(env.root, "note.txt")); !os.IsNotExist(err) {
		t.Fatalf("source still present: %v", err)
	}

	// 2. The trash listing shows the entry.
	resp = env.authed(t, http.MethodGet, "/api/files/trash", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trash list: got %d", resp.StatusCode)
	}
	out = readBody(t, resp)
	entries, ok := out["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("trash entries: %+v", out)
	}

	// 3. The trash box is hidden from the normal listing.
	resp = env.authed(t, http.MethodGet, "/api/files/list?path="+env.realRoot(), "")
	out = readBody(t, resp)
	entries, _ = out["entries"].([]any)
	for _, e := range entries {
		m, _ := e.(map[string]any)
		if m["name"] == ".atlas-trash" {
			t.Fatalf("trash box visible in listing: %+v", m)
		}
	}

	// 4. Restore the entry.
	body, _ = json.Marshal(map[string]string{
		"path": trashPath, "dest": env.realRoot(),
	})
	resp = env.authed(t, http.MethodPost, "/api/files/trash/restore", string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore: got %d", resp.StatusCode)
	}
	data, err := os.ReadFile(filepath.Join(env.root, "note.txt"))
	if err != nil || string(data) != "hello trash" {
		t.Fatalf("restored content: %q err=%v", data, err)
	}

	// 5. Trash again and empty the box.
	body, _ = json.Marshal(map[string]string{"path": filepath.Join(env.root, "note.txt")})
	resp = env.authed(t, http.MethodPost, "/api/files/trash", string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trash 2: got %d", resp.StatusCode)
	}
	resp = env.authed(t, http.MethodPost, "/api/files/trash/empty", "{}")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trash empty: got %d", resp.StatusCode)
	}
	out = readBody(t, resp)
	if n, _ := out["removed"].(float64); n != 1 {
		t.Fatalf("removed count: %+v", out)
	}
}

// TestFilesArchiveListAndMembersExtract checks the archive listing and the
// selective extraction (§8.2 arşiv içi gezinme).
func TestFilesArchiveListAndMembersExtract(t *testing.T) {
	env := newFilesTestEnv(t)

	env.write(t, filepath.Join(env.root, "one.txt"), "first")
	env.write(t, filepath.Join(env.root, "two.txt"), "second")

	zipPath := filepath.Join(env.root, "bundle.zip")
	body, _ := json.Marshal(map[string]any{
		"paths": []string{filepath.Join(env.root, "one.txt"), filepath.Join(env.root, "two.txt")},
		"dest":  zipPath,
	})
	resp := env.authed(t, http.MethodPost, "/api/files/archive/create", string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive create: got %d", resp.StatusCode)
	}

	// The archive lists its members.
	resp = env.authed(t, http.MethodGet, "/api/files/archive?path="+zipPath, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive list: got %d", resp.StatusCode)
	}
	out := readBody(t, resp)
	entries, ok := out["entries"].([]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("archive entries: %+v", out)
	}

	// Extracting only one member creates just that file.
	dest := filepath.Join(env.root, "out")
	body, _ = json.Marshal(map[string]any{
		"archive": zipPath, "dest": dest, "members": []string{"one.txt"},
	})
	resp = env.authed(t, http.MethodPost, "/api/files/archive/extract", string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive extract: got %d", resp.StatusCode)
	}
	out = readBody(t, resp)
	if n, _ := out["count"].(float64); n != 1 {
		t.Fatalf("extracted count: %+v", out)
	}
	if _, err := os.Stat(filepath.Join(dest, "one.txt")); err != nil {
		t.Fatalf("extracted member missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "two.txt")); !os.IsNotExist(err) {
		t.Fatalf("unselected member extracted: %v", err)
	}
}
