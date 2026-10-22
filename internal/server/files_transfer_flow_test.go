package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// initUpload starts a resumable upload session and returns its id.
func (env *filesTestEnv) initUpload(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodPost, "/api/files/upload/init", string(raw))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload init: got %d", resp.StatusCode)
	}
	return readBody(t, resp)
}

// putChunk uploads one raw chunk of a session.
func (env *filesTestEnv) putChunk(t *testing.T, id string, offset int64, data []byte) *http.Response {
	t.Helper()
	url := env.ts.URL + "/api/files/upload/chunk?id=" + id +
		"&offset=" + strconv.FormatInt(offset, 10) +
		"&length=" + strconv.FormatInt(int64(len(data)), 10)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(csrfHeader, env.csrf.Value)
	req.AddCookie(env.session)
	req.AddCookie(env.csrf)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// completeUpload finalizes a session and returns the response body.
func (env *filesTestEnv) completeUpload(t *testing.T, id string) map[string]any {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodPost, "/api/files/upload/complete", string(raw))
	data := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload complete: got %d body=%v", resp.StatusCode, data)
	}
	return data
}

// TestResumableUploadChunkedWithHash walks the full §8.3 flow: init, chunk,
// status, complete with SHA-256 verification and undo.
func TestResumableUploadChunkedWithHash(t *testing.T) {
	env := newFilesTestEnv(t)
	payload := []byte("atlas resumable transfer payload")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])

	// 1. Init a session, uploaded in 16 byte chunks.
	init := env.initUpload(t, map[string]any{
		"dir": env.root, "name": "resumed.bin", "size": int64(len(payload)),
		"chunk_size": 16, "sha256": hash, "conflict": "overwrite",
	})
	id, _ := init["id"].(string)
	if id == "" {
		t.Fatalf("no session id: %v", init)
	}

	// 2. Upload the first half.
	resp := env.putChunk(t, id, 0, payload[:16])
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chunk 1: got %d", resp.StatusCode)
	}

	// 3. Status reports the missing range (resume support).
	resp = env.authed(t, http.MethodGet, "/api/files/upload/status?id="+id, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d", resp.StatusCode)
	}
	st := readBody(t, resp)
	missing, _ := st["missing"].([]any)
	if len(missing) != 1 {
		t.Fatalf("missing ranges = %v", st["missing"])
	}
	rng, _ := missing[0].([]any)
	if len(rng) != 2 || rng[0].(float64) != 16 {
		t.Fatalf("missing range = %v", missing[0])
	}

	// 4. Completing early is rejected.
	raw, _ := json.Marshal(map[string]string{"id": id})
	resp = env.authed(t, http.MethodPost, "/api/files/upload/complete", string(raw))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("incomplete complete: got %d, want 409", resp.StatusCode)
	}

	// 5. Upload the rest and complete.
	resp = env.putChunk(t, id, 16, payload[16:])
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chunk 2: got %d", resp.StatusCode)
	}
	done := env.completeUpload(t, id)
	if done["sha256"] != hash {
		t.Fatalf("sha256 = %v, want %v", done["sha256"], hash)
	}
	if done["reversible"] != true {
		t.Fatalf("expected reversible upload: %v", done)
	}
	data, err := os.ReadFile(filepath.Join(env.root, "resumed.bin"))
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("stored content mismatch: %q err=%v", data, err)
	}

	// 6. Undo removes the uploaded file again.
	auditID, _ := done["audit_id"].(string)
	if err := env.undo(t, auditID); err != nil {
		t.Fatalf("undo upload: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.root, "resumed.bin")); !os.IsNotExist(err) {
		t.Fatal("undo did not remove the uploaded file")
	}
}

// TestResumableUploadHashMismatchRejected verifies the SHA-256 integrity check.
func TestResumableUploadHashMismatchRejected(t *testing.T) {
	env := newFilesTestEnv(t)
	payload := []byte("payload")
	wrong := sha256.Sum256([]byte("different"))

	init := env.initUpload(t, map[string]any{
		"dir": env.root, "name": "bad.bin", "size": int64(len(payload)),
		"sha256": hex.EncodeToString(wrong[:]),
	})
	id, _ := init["id"].(string)
	resp := env.putChunk(t, id, 0, payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chunk: got %d", resp.StatusCode)
	}
	raw, _ := json.Marshal(map[string]string{"id": id})
	resp = env.authed(t, http.MethodPost, "/api/files/upload/complete", string(raw))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("hash mismatch: got %d, want 409", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(env.root, "bad.bin")); !os.IsNotExist(err) {
		t.Fatal("file must not be written when the hash does not match")
	}
}

// TestUploadConflictPolicies covers overwrite / rename / skip (§8.3).
func TestUploadConflictPolicies(t *testing.T) {
	env := newFilesTestEnv(t)
	target := filepath.Join(env.root, "conflict.txt")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	upload := func(name, conflict string) map[string]any {
		init := env.initUpload(t, map[string]any{
			"dir": env.root, "name": name, "size": 3, "conflict": conflict,
		})
		id, _ := init["id"].(string)
		resp := env.putChunk(t, id, 0, []byte("new"))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("chunk: got %d", resp.StatusCode)
		}
		return env.completeUpload(t, id)
	}

	// skip keeps the original content.
	res := upload("conflict.txt", "skip")
	if res["skipped"] != true {
		t.Fatalf("skip result = %v", res)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "original" {
		t.Fatalf("skip overwrote the file: %q", data)
	}

	// rename writes a sibling file and keeps the original.
	res = upload("conflict.txt", "rename")
	path, _ := res["path"].(string)
	if path == target {
		t.Fatalf("rename did not create a new file: %v", res)
	}
	data, _ = os.ReadFile(target)
	if string(data) != "original" {
		t.Fatalf("rename overwrote the original: %q", data)
	}

	// overwrite replaces the content.
	res = upload("conflict.txt", "overwrite")
	if res["skipped"] == true {
		t.Fatalf("overwrite was skipped: %v", res)
	}
	data, _ = os.ReadFile(target)
	if string(data) != "new" {
		t.Fatalf("overwrite did not replace content: %q", data)
	}
}

// TestUploadFolderRelativePath checks that a folder upload recreates the
// relative directory structure and rejects traversal attempts.
func TestUploadFolderRelativePath(t *testing.T) {
	env := newFilesTestEnv(t)

	// 1. A relative path creates the nested directory.
	init := env.initUpload(t, map[string]any{
		"dir": env.root, "name": "a.txt", "rel_path": "sub/dir",
		"size": 5,
	})
	id, _ := init["id"].(string)
	resp := env.putChunk(t, id, 0, []byte("hello"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chunk: got %d", resp.StatusCode)
	}
	res := env.completeUpload(t, id)
	// macOS symlinks /var -> /private/var; compare resolved paths.
	want := filepath.Join(env.realRoot(), "sub", "dir", "a.txt")
	if res["path"] != want {
		t.Fatalf("path = %v, want %v", res["path"], want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("nested file missing: %v", err)
	}

	// 2. A traversal relative path is rejected at init time.
	resp = env.authed(t, http.MethodPost, "/api/files/upload/init",
		`{"dir":"`+env.root+`","name":"x.txt","rel_path":"../escape","size":1}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("traversal rel_path: got %d, want 400", resp.StatusCode)
	}
}

// TestFolderDownloadStreamsZip verifies the streamed folder download.
func TestFolderDownloadStreamsZip(t *testing.T) {
	env := newFilesTestEnv(t)
	if err := os.MkdirAll(filepath.Join(env.root, "pack", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.root, "pack", "one.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.root, "pack", "nested", "two.txt"), []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp := env.authed(t, http.MethodGet,
		"/api/files/download/folder?path="+filepath.Join(env.root, "pack"), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("folder download: got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) < 4 || string(body[:2]) != "PK" {
		t.Fatalf("not a zip archive: %q", body[:min(4, len(body))])
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content type = %q", ct)
	}
}
