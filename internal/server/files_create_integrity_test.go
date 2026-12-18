package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/atlas-panel/atlas/internal/filemanager"
)

func TestCreatedFileUndoPreservesLaterEdits(t *testing.T) {
	for _, operation := range []string{"copy", "copy-tree", "compress", "extract", "extract-members"} {
		t.Run(operation, func(t *testing.T) {
			env := newFilesTestEnv(t)
			auditID, paths := createFilesForUndo(t, env, operation)
			originals := make([][]byte, len(paths))
			for i, path := range paths {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				originals[i] = data
			}
			body, err := json.Marshal(map[string]string{"audit_log_id": auditID})
			if err != nil {
				t.Fatal(err)
			}
			resp := env.authed(t, http.MethodPost, "/api/undo/preview", string(body))
			preview := readBody(t, resp)
			if resp.StatusCode != http.StatusOK || preview["conflict"] != nil {
				t.Fatalf("unchanged create preview: %d %v", resp.StatusCode, preview)
			}
			// A successful preview must not permit removing a later edit. For a
			// multi-file operation the untouched members must survive too.
			edited := append(append([]byte(nil), originals[0]...), []byte("later edit")...)
			if err := os.WriteFile(paths[0], edited, 0600); err != nil {
				t.Fatal(err)
			}
			resp = env.authed(t, http.MethodPost, "/api/undo", string(body))
			result := readBody(t, resp)
			if resp.StatusCode != http.StatusConflict || result["conflict"] == nil {
				t.Fatalf("edited create undo: %d %v", resp.StatusCode, result)
			}
			if done, _ := result["undone_ids"].([]any); len(done) != 0 {
				t.Fatalf("conflicted batch changed members: %v", done)
			}
			for i, path := range paths {
				want := originals[i]
				if i == 0 {
					want = edited
				}
				if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, want) {
					t.Fatalf("conflict changed %s: %q, %v", path, data, err)
				}
			}
			resp = env.authed(t, http.MethodPost, "/api/undo/preview", string(body))
			preview = readBody(t, resp)
			if resp.StatusCode != http.StatusOK || preview["conflict"] == nil {
				t.Fatalf("edited create preview: %d %v", resp.StatusCode, preview)
			}
			// Restoring the original output makes the same action safely
			// retryable; this also checks that all batch members are recorded.
			if err := os.WriteFile(paths[0], originals[0], 0600); err != nil {
				t.Fatal(err)
			}
			resp = env.authed(t, http.MethodPost, "/api/undo", string(body))
			result = readBody(t, resp)
			done, _ := result["undone_ids"].([]any)
			if resp.StatusCode != http.StatusOK || len(done) != len(paths) {
				t.Fatalf("unchanged create undo retry: %d %v", resp.StatusCode, result)
			}
			for _, path := range paths {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("undo left created file %s: %v", path, err)
				}
			}
		})
	}
}

func createFilesForUndo(t *testing.T, env *filesTestEnv, operation string) (string, []string) {
	t.Helper()
	source := filepath.Join(env.root, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	one, two := filepath.Join(source, "one.txt"), filepath.Join(source, "two.txt")
	for path, content := range map[string]string{one: "one", two: "two"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(env.root, "output")
	endpoint := "/api/files/copy"
	var request map[string]any
	var paths []string
	switch operation {
	case "copy":
		request = map[string]any{"from": one, "to": dest}
		paths = []string{dest}
	case "copy-tree":
		request = map[string]any{"from": source, "to": dest}
		paths = []string{filepath.Join(dest, "one.txt"), filepath.Join(dest, "two.txt")}
	case "compress":
		endpoint = "/api/files/archive/create"
		dest += ".zip"
		request = map[string]any{"paths": []string{one, two}, "dest": dest}
		paths = []string{dest}
	case "extract", "extract-members":
		manager, err := filemanager.New([]string{env.root}, filemanager.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		archive := filepath.Join(env.root, "source.zip")
		if err := manager.CreateZip(archive, []string{one, two}); err != nil {
			t.Fatal(err)
		}
		endpoint = "/api/files/archive/extract"
		request = map[string]any{"archive": archive, "dest": dest}
		paths = []string{filepath.Join(dest, "one.txt"), filepath.Join(dest, "two.txt")}
		if operation == "extract-members" {
			request["members"] = []string{"one.txt"}
			paths = paths[:1]
		}
	default:
		t.Fatalf("unknown create operation %q", operation)
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodPost, endpoint, string(body))
	result := readBody(t, resp)
	auditID, _ := result["audit_id"].(string)
	if resp.StatusCode != http.StatusOK || result["reversible"] != true || auditID == "" {
		t.Fatalf("create operation %s: %d %v", operation, resp.StatusCode, result)
	}
	return auditID, paths
}

func TestArchiveCreatePreservesExistingDestination(t *testing.T) {
	env := newFilesTestEnv(t)
	source, dest := filepath.Join(env.root, "source.txt"), filepath.Join(env.root, "existing.zip")
	for path, content := range map[string]string{source: "source", dest: "keep existing data"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	body, err := json.Marshal(map[string]any{"paths": []string{source}, "dest": dest})
	if err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodPost, "/api/files/archive/create", string(body))
	result := readBody(t, resp)
	if resp.StatusCode != http.StatusConflict || result["reversible"] == true {
		t.Fatalf("existing archive destination: %d %v", resp.StatusCode, result)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "keep existing data" {
		t.Fatalf("existing destination was overwritten: %q, %v", data, err)
	}
}
