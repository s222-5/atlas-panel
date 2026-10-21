package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// TestFileMutationsUndo covers mkdir/rename/copy/move/chmod with the undo
// trail: every reversible action must be restorable.
func TestFileMutationsUndo(t *testing.T) {
	env := newFilesTestEnv(t)

	// 1. mkdir creates a directory.
	mkBody, _ := json.Marshal(map[string]string{"path": filepath.Join(env.root, "sub")})
	resp := env.authed(t, http.MethodPost, "/api/files/mkdir", string(mkBody))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mkdir: got %d", resp.StatusCode)
	}
	if fi, err := os.Stat(filepath.Join(env.root, "sub")); err != nil || !fi.IsDir() {
		t.Fatalf("mkdir did not create a directory: %v", err)
	}

	// 2. write a file inside it.
	target := filepath.Join(env.root, "sub", "a.txt")
	env.write(t, target, "hello")

	// 3. rename is reversible.
	renamed := filepath.Join(env.root, "sub", "b.txt")
	renBody, _ := json.Marshal(map[string]string{"from": target, "to": renamed})
	resp = env.authed(t, http.MethodPost, "/api/files/rename", string(renBody))
	renData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || renData["reversible"] != true {
		t.Fatalf("rename: got %d %v", resp.StatusCode, renData)
	}
	if err := env.undo(t, renData["audit_id"].(string)); err != nil {
		t.Fatalf("undo rename: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("undo rename did not restore %s: %v", target, err)
	}

	// 4. copy creates a second file and is reversible.
	copyBody, _ := json.Marshal(map[string]string{
		"from": target,
		"to":   filepath.Join(env.root, "sub", "copy.txt"),
	})
	resp = env.authed(t, http.MethodPost, "/api/files/copy", string(copyBody))
	copyData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || copyData["reversible"] != true {
		t.Fatalf("copy: got %d %v", resp.StatusCode, copyData)
	}
	if err := env.undo(t, copyData["audit_id"].(string)); err != nil {
		t.Fatalf("undo copy: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.root, "sub", "copy.txt")); !os.IsNotExist(err) {
		t.Fatal("undo copy did not remove the copy")
	}

	// 5. move is reversible.
	moveBody, _ := json.Marshal(map[string]string{
		"from": target,
		"to":   filepath.Join(env.root, "moved.txt"),
	})
	resp = env.authed(t, http.MethodPost, "/api/files/move", string(moveBody))
	moveData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || moveData["reversible"] != true {
		t.Fatalf("move: got %d %v", resp.StatusCode, moveData)
	}
	if err := env.undo(t, moveData["audit_id"].(string)); err != nil {
		t.Fatalf("undo move: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("undo move did not restore %s: %v", target, err)
	}

	// 6. chmod is reversible.
	chmodBody, _ := json.Marshal(map[string]string{"path": target, "mode": "0600"})
	resp = env.authed(t, http.MethodPost, "/api/files/chmod", string(chmodBody))
	chmodData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || chmodData["reversible"] != true {
		t.Fatalf("chmod: got %d %v", resp.StatusCode, chmodData)
	}
	fi, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("chmod did not apply: %v", fi.Mode().Perm())
	}
	if err := env.undo(t, chmodData["audit_id"].(string)); err != nil {
		t.Fatalf("undo chmod: %v", err)
	}
}

// TestFileSymlinkEscapeRejected ensures a symlink inside the root cannot be
// used to read or list files outside of it.
func TestFileSymlinkEscapeRejected(t *testing.T) {
	env := newFilesTestEnv(t)

	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("classified"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(env.root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	// Reading through the symlink is refused.
	resp := env.authed(t, http.MethodGet,
		"/api/files/read?path="+filepath.Join(link, "secret.txt"), "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("symlink read: got %d, want 400", resp.StatusCode)
	}

	// Listing the symlinked directory is refused too.
	resp = env.authed(t, http.MethodGet, "/api/files/list?path="+link, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("symlink list: got %d, want 400", resp.StatusCode)
	}
}

// TestFileUploadDownloadAndArchive covers multipart upload, download and the
// archive create/list/extract round trip.
func TestFileUploadDownloadAndArchive(t *testing.T) {
	env := newFilesTestEnv(t)

	// 1. Upload a file into the root.
	uploadPath := filepath.Join(env.root, "up.txt")
	uploadResp := env.upload(t, uploadPath, "uploaded bytes")
	if uploadResp.StatusCode != http.StatusOK {
		t.Fatalf("upload: got %d", uploadResp.StatusCode)
	}
	upData := readBody(t, uploadResp)
	if upData["created"] != true || upData["reversible"] != true {
		t.Fatalf("upload payload: %v", upData)
	}
	data, err := os.ReadFile(uploadPath)
	if err != nil || string(data) != "uploaded bytes" {
		t.Fatalf("upload content: %q err=%v", data, err)
	}

	// 2. Download returns the same bytes.
	resp := env.authed(t, http.MethodGet, "/api/files/download?path="+uploadPath, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download: got %d", resp.StatusCode)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "uploaded bytes" {
		t.Fatalf("download content: %q", buf.String())
	}

	// 3. Compress the file into a zip.
	zipPath := filepath.Join(env.root, "bundle.zip")
	zipBody, _ := json.Marshal(map[string]any{
		"paths": []string{uploadPath},
		"dest":  zipPath,
	})
	resp = env.authed(t, http.MethodPost, "/api/files/archive/create", string(zipBody))
	zipData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || zipData["reversible"] != true {
		t.Fatalf("archive create: got %d %v", resp.StatusCode, zipData)
	}
	if fi, err := os.Stat(zipPath); err != nil || fi.Size() == 0 {
		t.Fatalf("zip not created: %v", err)
	}

	// 4. Archive listing shows the member.
	resp = env.authed(t, http.MethodGet, "/api/files/archive?path="+zipPath, "")
	listData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive list: got %d", resp.StatusCode)
	}
	entries, _ := listData["entries"].([]any)
	if len(entries) == 0 {
		t.Fatalf("archive list empty: %v", listData)
	}

	// 5. Extract into a subdirectory.
	dest := filepath.Join(env.root, "out")
	extBody, _ := json.Marshal(map[string]string{"archive": zipPath, "dest": dest})
	resp = env.authed(t, http.MethodPost, "/api/files/archive/extract", string(extBody))
	extData := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive extract: got %d %v", resp.StatusCode, extData)
	}
	files, _ := extData["files"].([]any)
	if len(files) == 0 {
		t.Fatalf("extract returned no files: %v", extData)
	}
	if extData["reversible"] != true {
		t.Fatalf("extract not reversible: %v", extData)
	}
}
