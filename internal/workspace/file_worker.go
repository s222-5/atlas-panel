package workspace

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http/httputil"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/undo"
)

// ServeFile executes one operation synchronously on the OS thread restricted
// to this user's home. The worker exits before it can process another request.
func ServeFile(conn *net.UnixConn) error {
	home := os.Getenv("HOME")
	if !filepath.IsAbs(home) || filepath.Dir(home) != "/home" {
		return errors.New("invalid workspace root")
	}
	runtime.LockOSThread()
	if err := restrictWorkspace(home); err != nil {
		return err
	}

	manager, err := filemanager.New([]string{home}, filemanager.DefaultLimits())
	if err != nil {
		return err
	}
	var op fileOperation
	if err := readFileMessage(conn, &op, 1<<20); err != nil {
		return err
	}

	switch op.Kind {
	case "open":
		file, _, err := manager.Open(op.Path)
		var result fileResult
		setFileError(&result, err)
		if err != nil {
			return writeFileMessage(conn, &result)
		}
		defer file.Close()
		if err := writeFileMessage(conn, &result); err != nil {
			return err
		}
		return sendFile(conn, file)
	case "zip":
		writer := httputil.NewChunkedWriter(conn)
		count, size, err := manager.WriteZipStream(writer, op.Names)
		if closeErr := writer.Close(); closeErr != nil {
			return closeErr
		}
		result := fileResult{Count: count, Size: size}
		setFileError(&result, err)
		return writeFileMessage(conn, &result)
	default:
		result, err := runFileOperation(manager, home, op, conn)
		setFileError(&result, err)
		return writeFileMessage(conn, &result)
	}
}

// exactReader turns a transport truncation into a write failure so the
// existing atomic temporary-file replacement can discard the partial write.
type exactReader struct {
	io.LimitedReader
}

func (r *exactReader) Read(p []byte) (int, error) {
	n, err := r.LimitedReader.Read(p)
	if err == io.EOF && r.N != 0 {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
}

func runFileOperation(manager *filemanager.Manager, home string, op fileOperation, src io.Reader) (fileResult, error) {
	var r fileResult
	var err error
	limits := manager.Limits()
	if op.Size < 0 || op.Size > limits.MaxCopyBytes {
		return r, filemanager.ErrTooLarge
	}
	body := &exactReader{io.LimitedReader{R: src, N: op.Size}}
	switch op.Kind {
	case "resolve":
		r.Path, err = manager.Resolve(op.Path)
	case "list":
		r.Entries, err = manager.List(op.Path, op.Sort, op.Order)
	case "list-trash":
		r.Entries, err = manager.ListTrash()
	case "trash":
		r.Path, err = manager.Trash(op.Path)
	case "restore":
		r.Path, err = manager.Restore(op.Path, op.Dest)
	case "empty-trash":
		r.Count, err = manager.EmptyTrash()
	case "tree":
		r.Tree, err = manager.Tree(op.Path, op.Depth, op.Count)
	case "stat":
		r.Entry, err = manager.Stat(op.Path)
	case "read":
		if op.Size > limits.MaxEditBytes {
			return r, filemanager.ErrTooLarge
		}
		r.Data, r.Partial, err = manager.Read(op.Path, op.Size)
	case "write":
		r.Created, r.Capture, err = manager.WriteStream(op.Path, body, true)
	case "mkdir":
		err = manager.Mkdir(op.Path)
	case "rename":
		err = manager.Rename(op.Path, op.Dest)
	case "copy":
		var created filemanager.CreatedFile
		created, err = manager.CopyWithDigest(op.Path, op.Dest)
		if err == nil {
			r.CreatedFiles = []filemanager.CreatedFile{created}
		}
	case "copy-tree":
		r.CreatedFiles, err = manager.CopyTreeWithDigests(op.Path, op.Dest)
		r.Paths = filemanager.CreatedPaths(r.CreatedFiles)
	case "delete":
		r.Capture, err = manager.Delete(op.Path)
	case "chmod", "chown":
		err = changeMetadata(manager, home, op)
	case "search":
		r.Entries, err = manager.Search(op.Path, op.Dest, op.Depth)
	case "archive":
		r.Archive, err = manager.ArchiveList(op.Path)
	case "make-zip":
		var created filemanager.CreatedFile
		created, err = manager.CreateZipWithDigest(op.Dest, op.Names)
		if err == nil {
			r.CreatedFiles = []filemanager.CreatedFile{created}
		}
	case "extract":
		r.CreatedFiles, err = manager.ExtractMembersWithDigests(op.Path, op.Dest, op.Names)
		r.Paths = filemanager.CreatedPaths(r.CreatedFiles)
	case "upload":
		if len(op.Names) != 2 {
			return r, filemanager.ErrInvalidPath
		}
		r.Path, r.Created, r.Capture, r.Skipped, err = manager.FinalizeUpload(op.Path, op.Names[0], op.Names[1], body, op.Policy, op.Capture)
	case "undo-conflict", "undo", "redo":
		r.Conflict, err = runFileHistory(manager, home, op, body)
	default:
		err = errors.New("unknown workspace file operation")
	}
	return r, err
}

func changeMetadata(manager *filemanager.Manager, home string, op fileOperation) error {
	path, err := manager.Resolve(op.Path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(home, path)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	if op.Kind == "chmod" {
		return root.Chmod(rel, op.Mode)
	}
	return root.Chown(rel, op.UID, op.GID)
}

func runFileHistory(manager *filemanager.Manager, home string, op fileOperation, body io.Reader) (*undo.Conflict, error) {
	if op.Undo == nil || op.Undo.Type == models.UndoServiceToggle {
		return nil, filemanager.ErrInvalidPath
	}
	entry := *op.Undo
	resolve := manager.Resolve
	if entry.Type == models.UndoFileCreate {
		// A replaced leaf must remain visible to Lstat. Resolving the complete
		// path would follow a symlink and could delete its target during undo.
		resolve = func(path string) (string, error) { return resolveCreatedPath(manager, path) }
	}
	original, err := resolve(entry.OriginalPath)
	if err != nil {
		return nil, err
	}
	entry.OriginalPath = original
	if entry.NewPath != "" {
		entry.NewPath, err = manager.Resolve(entry.NewPath)
		if err != nil {
			return nil, err
		}
	}
	if op.Kind == "undo-conflict" || (op.Kind == "undo" && op.Strategy != undo.ResolutionForce) {
		conflict, err := undo.DetectConflict(&entry)
		if op.Kind == "undo-conflict" || err != nil {
			return conflict, err
		}
		if conflict != nil {
			return nil, &undo.ConflictError{Conflict: conflict}
		}
	}
	if op.Kind == "redo" {
		return nil, redoFile(manager, &entry, body)
	}
	switch entry.Type {
	case models.UndoFileCreate:
		err := os.Remove(entry.OriginalPath)
		if os.IsNotExist(err) {
			err = nil
		}
		return nil, err
	case models.UndoFileDelete, models.UndoFileModify:
		if entry.Type == models.UndoFileDelete {
			if err := os.MkdirAll(filepath.Dir(entry.OriginalPath), 0755); err != nil {
				return nil, err
			}
		}
		if _, _, err := manager.WriteStream(entry.OriginalPath, body, false); err != nil {
			return nil, err
		}
		return nil, changeMetadata(manager, home, fileOperation{Kind: "chmod", Path: entry.OriginalPath, Mode: entry.OriginalMode})
	case models.UndoFileRename:
		if op.Strategy == undo.ResolutionForce {
			return nil, os.Rename(entry.NewPath, entry.OriginalPath)
		}
		return nil, renameNoReplace(entry.NewPath, entry.OriginalPath)
	case models.UndoChmod:
		return nil, changeMetadata(manager, home, fileOperation{Kind: "chmod", Path: entry.OriginalPath, Mode: entry.OriginalMode})
	case models.UndoChown:
		return nil, changeMetadata(manager, home, fileOperation{Kind: "chown", Path: entry.OriginalPath, UID: entry.OriginalUID, GID: entry.OriginalGID})
	default:
		return nil, filemanager.ErrInvalidPath
	}
}

func resolveCreatedPath(manager *filemanager.Manager, path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", filemanager.ErrInvalidPath
	}
	path = filepath.Clean(path)
	parent, err := manager.Resolve(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func redoFile(manager *filemanager.Manager, entry *models.UndoEntry, body io.Reader) error {
	switch entry.Type {
	case models.UndoFileCreate:
		tmp, err := os.CreateTemp(filepath.Dir(entry.OriginalPath), ".atlas-redo-*")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		if _, err := io.Copy(tmp, body); err != nil {
			return err
		}
		if err := tmp.Chmod(entry.OriginalMode.Perm()); err != nil {
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		return renameNoReplace(tmp.Name(), entry.OriginalPath)
	case models.UndoFileDelete:
		file, _, err := manager.Open(entry.OriginalPath)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		defer file.Close()
		current, err := io.ReadAll(io.LimitReader(file, manager.Limits().MaxUndoFileBytes+1))
		if err != nil {
			return err
		}
		original, err := io.ReadAll(body)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, original) {
			return &undo.ConflictError{Conflict: &undo.Conflict{
				Type: undo.ConflictModifiedSince, Message: "restored file has changed since undo",
			}}
		}
		return os.Remove(entry.OriginalPath)
	case models.UndoFileRename:
		return renameNoReplace(entry.OriginalPath, entry.NewPath)
	default:
		return undo.ErrRedoUnsupported
	}
}
