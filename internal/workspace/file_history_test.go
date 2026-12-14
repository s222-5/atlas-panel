package workspace

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/undo"
)

func TestFileWorkerReturnsCreatedContentEvidence(t *testing.T) {
	for _, kind := range []string{"copy", "copy-tree", "make-zip", "extract"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			manager, err := filemanager.New([]string{home}, filemanager.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			sourceDir := filepath.Join(home, "source")
			if err := os.Mkdir(sourceDir, 0700); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(sourceDir, "file.txt")
			if err := os.WriteFile(source, []byte("source bytes"), 0600); err != nil {
				t.Fatal(err)
			}
			op := fileOperation{Kind: kind, Path: source, Dest: filepath.Join(home, "output")}
			switch kind {
			case "copy-tree":
				op.Path = sourceDir
			case "make-zip":
				op.Names = []string{source}
				op.Dest += ".zip"
			case "extract":
				op.Path = filepath.Join(home, "source.zip")
				if err := manager.CreateZip(op.Path, []string{source}); err != nil {
					t.Fatal(err)
				}
			}
			result, err := runFileOperation(manager, home, op, bytes.NewReader(nil))
			if err != nil {
				t.Fatal(err)
			}
			// The production protocol must carry content evidence as well as
			// the path fields understood by existing callers.
			var wire bytes.Buffer
			if err := writeFileMessage(&wire, &result); err != nil {
				t.Fatal(err)
			}
			decoded, err := readFileResult(&wire)
			if err != nil || len(decoded.CreatedFiles) != 1 {
				t.Fatalf("created evidence lost in worker result: %+v, %v", decoded.CreatedFiles, err)
			}
			created := decoded.CreatedFiles[0]
			data, err := os.ReadFile(created.Path)
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf("%x", sha256.Sum256(data)); created.SHA256 != want {
				t.Fatalf("created digest = %q, want %q", created.SHA256, want)
			}
			if kind == "copy-tree" || kind == "extract" {
				if len(decoded.Paths) != 1 || decoded.Paths[0] != created.Path {
					t.Fatalf("legacy path result changed: %+v", decoded.Paths)
				}
			}
			entry := models.UndoEntry{Type: models.UndoFileCreate, OriginalPath: created.Path,
				Metadata: map[string]string{"after_sha256": created.SHA256}}
			_, err = runFileHistory(manager, home, fileOperation{Kind: "undo", Undo: &entry, Strategy: undo.ResolutionCancel}, bytes.NewReader(nil))
			if err != nil {
				t.Fatalf("worker could not undo unchanged created output: %v", err)
			}
			if _, err := os.Lstat(created.Path); !os.IsNotExist(err) {
				t.Fatalf("worker undo left output: %v", err)
			}
		})
	}
}

func TestFileWorkerCreateUndoRevalidatesAfterPreview(t *testing.T) {
	for _, replacement := range []string{"edited", "directory", "symlink", "outside-symlink", "legacy"} {
		t.Run(replacement, func(t *testing.T) {
			home := t.TempDir()
			manager, err := filemanager.New([]string{home}, filemanager.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, "created.txt")
			data := []byte("original bytes")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			entry := models.UndoEntry{Type: models.UndoFileCreate, OriginalPath: path,
				Metadata: map[string]string{"after_sha256": fmt.Sprintf("%x", sha256.Sum256(data))}}
			preview := fileOperation{Kind: "undo-conflict", Undo: &entry}
			if conflict, err := runFileHistory(manager, home, preview, bytes.NewReader(nil)); err != nil || conflict != nil {
				t.Fatalf("initial preview: %+v, %v", conflict, err)
			}
			var target string
			wantType := undo.ConflictModifiedSince
			switch replacement {
			case "edited":
				if err := os.WriteFile(path, []byte("later edit"), 0600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				wantType = undo.ConflictReplacedSince
			case "symlink", "outside-symlink":
				targetDir := home
				if replacement == "outside-symlink" {
					targetDir = t.TempDir()
				}
				target = filepath.Join(targetDir, "unrelated.txt")
				// Matching bytes must not conceal that the original leaf was
				// replaced by a link to a different file.
				if err := os.WriteFile(target, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("symlinks unsupported: %v", err)
				}
				wantType = undo.ConflictReplacedSince
			case "legacy":
				entry.Metadata = nil
			}
			conflict, err := runFileHistory(manager, home, preview, bytes.NewReader(nil))
			if err != nil || conflict == nil || conflict.Type != wantType {
				t.Fatalf("replacement preview: %+v, %v", conflict, err)
			}
			execute := fileOperation{Kind: "undo", Undo: &entry, Strategy: undo.ResolutionCancel}
			_, err = runFileHistory(manager, home, execute, bytes.NewReader(nil))
			var conflictError *undo.ConflictError
			if !errors.As(err, &conflictError) || conflictError.Conflict.Type != wantType {
				t.Fatalf("worker must recheck before undo: %v", err)
			}
			info, err := os.Lstat(path)
			if err != nil {
				t.Fatalf("conflicted path was removed: %v", err)
			}
			if replacement == "edited" {
				if current, err := os.ReadFile(path); err != nil || string(current) != "later edit" {
					t.Fatalf("edited contents lost: %q, %v", current, err)
				}
			}
			if target != "" {
				if info.Mode()&os.ModeSymlink == 0 {
					t.Fatal("conflict changed the replacement link")
				}
				// Explicit force removes the recorded path, never the link's
				// referent, even when that referent has identical bytes.
				execute.Strategy = undo.ResolutionForce
				if _, err := runFileHistory(manager, home, execute, bytes.NewReader(nil)); err != nil {
					t.Fatalf("forced link removal failed: %v", err)
				}
				if current, err := os.ReadFile(target); err != nil || !bytes.Equal(current, data) {
					t.Fatalf("unrelated symlink target changed: %q, %v", current, err)
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("forced undo did not remove replacement link: %v", err)
				}
			}
		})
	}
}

func TestFileWorkerCreateUndoKeepsWorkspaceBoundary(t *testing.T) {
	home := t.TempDir()
	manager, err := filemanager.New([]string{home}, filemanager.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	data := []byte("other workspace contents")
	if err := os.WriteFile(outside, data, 0600); err != nil {
		t.Fatal(err)
	}
	entry := models.UndoEntry{Type: models.UndoFileCreate, OriginalPath: outside,
		Metadata: map[string]string{"after_sha256": fmt.Sprintf("%x", sha256.Sum256(data))}}
	for _, strategy := range []undo.ResolutionStrategy{undo.ResolutionCancel, undo.ResolutionForce} {
		_, err := runFileHistory(manager, home, fileOperation{Kind: "undo", Undo: &entry, Strategy: strategy}, bytes.NewReader(nil))
		if !errors.Is(err, filemanager.ErrOutsideRoot) {
			t.Fatalf("%s undo escaped workspace: %v", strategy, err)
		}
	}
	if current, err := os.ReadFile(outside); err != nil || !bytes.Equal(current, data) {
		t.Fatalf("outside workspace data changed: %q, %v", current, err)
	}
}
