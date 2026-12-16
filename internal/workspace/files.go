package workspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http/httputil"
	"os"
	"path/filepath"
	"time"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/models"
	"github.com/atlas-panel/atlas/internal/undo"
	"golang.org/x/sys/unix"
)

const maxFileMessage = 96 << 20 // A 64 MiB undo capture plus JSON overhead.

type fileOperation struct {
	Kind     string
	Path     string
	Dest     string
	Names    []string
	Sort     string
	Order    string
	Depth    int
	Count    int
	Size     int64
	Mode     os.FileMode
	UID      int
	GID      int
	Policy   filemanager.ConflictPolicy
	Capture  bool
	Undo     *models.UndoEntry
	Strategy undo.ResolutionStrategy
}

type fileResult struct {
	Error        string
	Code         string
	Entries      []filemanager.Entry
	Tree         []*filemanager.TreeNode
	Archive      []filemanager.ArchiveEntry
	Entry        filemanager.Entry
	Capture      *filemanager.Capture
	Conflict     *undo.Conflict
	Data         []byte
	Paths        []string
	CreatedFiles []filemanager.CreatedFile
	Path         string
	Count        int
	Size         int64
	Partial      bool
	Created      bool
	Skipped      bool
}

type Files struct {
	client  *Client
	ctx     context.Context
	id      string
	account Account
}

var _ filemanager.Filesystem = (*Files)(nil)

func (c *Client) Files(ctx context.Context, id string, account Account) *Files {
	return &Files{client: c, ctx: ctx, id: id, account: account}
}

func (f *Files) Roots() []string            { return []string{f.account.Home} }
func (f *Files) Limits() filemanager.Limits { return filemanager.DefaultLimits() }
func (f *Files) TrashDir() string           { return filepath.Join(f.account.Home, filemanager.TrashName) }

func (f *Files) connect(op fileOperation) (*net.UnixConn, func(), error) {
	conn, err := f.client.ipc.Open(f.ctx, ipc.RequestMeta{UserID: f.id}, fileRequest)
	if err != nil {
		return nil, nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	stop := context.AfterFunc(f.ctx, func() { _ = conn.Close() })
	closeConn := func() {
		stop()
		_ = conn.Close()
	}
	if err := writeFileMessage(conn, &op); err != nil {
		closeConn()
		return nil, nil, err
	}
	return conn, closeConn, nil
}

func (f *Files) call(op fileOperation, src io.Reader) (fileResult, error) {
	conn, closeConn, err := f.connect(op)
	if err != nil {
		return fileResult{}, err
	}
	defer closeConn()
	if src != nil {
		if _, err := io.Copy(conn, src); err != nil {
			return fileResult{}, err
		}
		if err := conn.CloseWrite(); err != nil {
			return fileResult{}, err
		}
	}
	return readFileResult(conn)
}

func (f *Files) Open(path string) (*os.File, os.FileInfo, error) {
	conn, closeConn, err := f.connect(fileOperation{Kind: "open", Path: path})
	if err != nil {
		return nil, nil, err
	}
	defer closeConn()
	if _, err := readFileResult(conn); err != nil {
		return nil, nil, err
	}
	file, err := receiveFile(conn, filepath.Base(path))
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, info, nil
}

func (f *Files) WriteZipStream(w io.Writer, paths []string) (int, int64, error) {
	conn, closeConn, err := f.connect(fileOperation{Kind: "zip", Names: paths})
	if err != nil {
		return 0, 0, err
	}
	defer closeConn()
	// The chunked reader and result decoder share a reader because decoding
	// the final chunk can read ahead into the result frame.
	reader := bufio.NewReader(conn)
	if _, err := io.Copy(w, httputil.NewChunkedReader(reader)); err != nil {
		return 0, 0, err
	}
	result, err := readFileResult(reader)
	return result.Count, result.Size, err
}

func (f *Files) Write(path string, data []byte) (bool, *filemanager.Capture, error) {
	r, err := f.call(fileOperation{Kind: "write", Path: path, Size: int64(len(data))}, bytes.NewReader(data))
	return r.Created, r.Capture, err
}

func (f *Files) FinalizeUpload(dir, name, rel string, src io.Reader, policy filemanager.ConflictPolicy, capture bool) (string, bool, *filemanager.Capture, bool, error) {
	file, ok := src.(*os.File)
	if !ok {
		return "", false, nil, false, errors.New("workspace upload requires a staged file")
	}
	info, err := file.Stat()
	if err != nil {
		return "", false, nil, false, err
	}
	r, err := f.call(fileOperation{Kind: "upload", Path: dir, Names: []string{name, rel}, Policy: policy, Capture: capture, Size: info.Size()}, src)
	return r.Path, r.Created, r.Capture, r.Skipped, err
}

func (f *Files) UndoFile(entry *models.UndoEntry, data []byte, redo bool, strategy undo.ResolutionStrategy) error {
	kind := "undo"
	if redo {
		kind = "redo"
	}
	_, err := f.call(fileOperation{Kind: kind, Undo: entry, Strategy: strategy, Size: int64(len(data))}, bytes.NewReader(data))
	return err
}

func (f *Files) UndoConflict(entry *models.UndoEntry) (*undo.Conflict, error) {
	r, err := f.call(fileOperation{Kind: "undo-conflict", Undo: entry}, nil)
	return r.Conflict, err
}

func writeFileMessage(w io.Writer, message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(data) > maxFileMessage {
		return filemanager.ErrTooLarge
	}
	var prefix [4]byte
	binary.BigEndian.PutUint32(prefix[:], uint32(len(data)))
	buffers := net.Buffers{prefix[:], data}
	_, err = buffers.WriteTo(w)
	return err
}

func readFileMessage(r io.Reader, message any, max uint32) error {
	var prefix [4]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n > max {
		return filemanager.ErrTooLarge
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	return json.Unmarshal(data, message)
}

func sendFile(conn *net.UnixConn, file *os.File) error {
	_, _, err := conn.WriteMsgUnix([]byte{1}, unix.UnixRights(int(file.Fd())), nil)
	return err
}

func receiveFile(conn *net.UnixConn, name string) (*os.File, error) {
	var data [1]byte
	control := make([]byte, unix.CmsgSpace(4))
	n, size, flags, _, err := conn.ReadMsgUnix(data[:], control)
	if err != nil {
		return nil, err
	}
	messages, err := unix.ParseSocketControlMessage(control[:size])
	if err != nil {
		return nil, err
	}
	var fds []int
	for _, message := range messages {
		rights, err := unix.ParseUnixRights(&message)
		if err == nil {
			fds = append(fds, rights...)
		}
	}
	if n != 1 || data[0] != 1 || flags&unix.MSG_CTRUNC != 0 || len(fds) != 1 {
		for _, fd := range fds {
			_ = unix.Close(fd)
		}
		return nil, errors.New("invalid workspace file descriptor")
	}
	unix.CloseOnExec(fds[0])
	return os.NewFile(uintptr(fds[0]), name), nil
}

var fileErrors = []struct {
	code string
	err  error
}{
	{"outside_root", filemanager.ErrOutsideRoot},
	{"invalid_path", filemanager.ErrInvalidPath},
	{"too_large", filemanager.ErrTooLarge},
	{"encrypted", filemanager.ErrEncrypted},
	{"not_empty", filemanager.ErrNotEmptyDir},
	{"name_conflict", filemanager.ErrNameConflict},
	{"missing", fs.ErrNotExist},
	{"permission", fs.ErrPermission},
	{"unsupported_redo", undo.ErrRedoUnsupported},
}

func setFileError(result *fileResult, err error) {
	if err == nil {
		return
	}
	result.Error = err.Error()
	var conflict *undo.ConflictError
	if errors.As(err, &conflict) {
		result.Code, result.Conflict = "conflict", conflict.Conflict
		return
	}
	for _, known := range fileErrors {
		if errors.Is(err, known.err) {
			result.Code = known.code
			return
		}
	}
}

func readFileResult(r io.Reader) (fileResult, error) {
	var result fileResult
	if err := readFileMessage(r, &result, maxFileMessage); err != nil {
		return result, err
	}
	if result.Error == "" {
		return result, nil
	}
	if result.Code == "conflict" && result.Conflict != nil {
		return result, &undo.ConflictError{Conflict: result.Conflict}
	}
	for _, known := range fileErrors {
		if result.Code == known.code {
			return result, fmt.Errorf("%s: %w", result.Error, known.err)
		}
	}
	return result, errors.New(result.Error)
}

func (f *Files) Resolve(path string) (string, error) {
	r, err := f.call(fileOperation{Kind: "resolve", Path: path}, nil)
	return r.Path, err
}

func (f *Files) List(path, sort, order string) ([]filemanager.Entry, error) {
	r, err := f.call(fileOperation{Kind: "list", Path: path, Sort: sort, Order: order}, nil)
	return r.Entries, err
}

func (f *Files) ListTrash() ([]filemanager.Entry, error) {
	r, err := f.call(fileOperation{Kind: "list-trash"}, nil)
	return r.Entries, err
}

func (f *Files) Trash(path string) (string, error) {
	r, err := f.call(fileOperation{Kind: "trash", Path: path}, nil)
	return r.Path, err
}

func (f *Files) Restore(path, dest string) (string, error) {
	r, err := f.call(fileOperation{Kind: "restore", Path: path, Dest: dest}, nil)
	return r.Path, err
}

func (f *Files) EmptyTrash() (int, error) {
	r, err := f.call(fileOperation{Kind: "empty-trash"}, nil)
	return r.Count, err
}

func (f *Files) Tree(path string, depth, count int) ([]*filemanager.TreeNode, error) {
	r, err := f.call(fileOperation{Kind: "tree", Path: path, Depth: depth, Count: count}, nil)
	return r.Tree, err
}

func (f *Files) Stat(path string) (filemanager.Entry, error) {
	r, err := f.call(fileOperation{Kind: "stat", Path: path}, nil)
	return r.Entry, err
}

func (f *Files) Read(path string, size int64) ([]byte, bool, error) {
	r, err := f.call(fileOperation{Kind: "read", Path: path, Size: size}, nil)
	return r.Data, r.Partial, err
}

func (f *Files) Mkdir(path string) error {
	_, err := f.call(fileOperation{Kind: "mkdir", Path: path}, nil)
	return err
}

func (f *Files) Rename(path, dest string) error {
	_, err := f.call(fileOperation{Kind: "rename", Path: path, Dest: dest}, nil)
	return err
}

func (f *Files) Copy(path, dest string) error {
	_, err := f.call(fileOperation{Kind: "copy", Path: path, Dest: dest}, nil)
	return err
}

func (f *Files) CopyWithDigest(path, dest string) (filemanager.CreatedFile, error) {
	r, err := f.call(fileOperation{Kind: "copy", Path: path, Dest: dest}, nil)
	return createdFileResult(r, err)
}

func (f *Files) CopyTree(path, dest string) ([]string, error) {
	r, err := f.call(fileOperation{Kind: "copy-tree", Path: path, Dest: dest}, nil)
	return r.Paths, err
}

func (f *Files) CopyTreeWithDigests(path, dest string) ([]filemanager.CreatedFile, error) {
	r, err := f.call(fileOperation{Kind: "copy-tree", Path: path, Dest: dest}, nil)
	return r.CreatedFiles, err
}

func (f *Files) Delete(path string) (*filemanager.Capture, error) {
	r, err := f.call(fileOperation{Kind: "delete", Path: path}, nil)
	return r.Capture, err
}

func (f *Files) Chmod(path string, mode os.FileMode) error {
	_, err := f.call(fileOperation{Kind: "chmod", Path: path, Mode: mode}, nil)
	return err
}

func (f *Files) Chown(path string, uid, gid int) error {
	_, err := f.call(fileOperation{Kind: "chown", Path: path, UID: uid, GID: gid}, nil)
	return err
}

func (f *Files) Search(path, query string, depth int) ([]filemanager.Entry, error) {
	r, err := f.call(fileOperation{Kind: "search", Path: path, Dest: query, Depth: depth}, nil)
	return r.Entries, err
}

func (f *Files) ArchiveList(path string) ([]filemanager.ArchiveEntry, error) {
	r, err := f.call(fileOperation{Kind: "archive", Path: path}, nil)
	return r.Archive, err
}

func (f *Files) CreateZip(dest string, paths []string) error {
	_, err := f.call(fileOperation{Kind: "make-zip", Dest: dest, Names: paths}, nil)
	return err
}

func (f *Files) CreateZipWithDigest(dest string, paths []string) (filemanager.CreatedFile, error) {
	r, err := f.call(fileOperation{Kind: "make-zip", Dest: dest, Names: paths}, nil)
	return createdFileResult(r, err)
}

func (f *Files) ExtractMembers(path, dest string, names []string) ([]string, error) {
	r, err := f.call(fileOperation{Kind: "extract", Path: path, Dest: dest, Names: names}, nil)
	return r.Paths, err
}

func (f *Files) ExtractMembersWithDigests(path, dest string, names []string) ([]filemanager.CreatedFile, error) {
	r, err := f.call(fileOperation{Kind: "extract", Path: path, Dest: dest, Names: names}, nil)
	return r.CreatedFiles, err
}

func createdFileResult(result fileResult, err error) (filemanager.CreatedFile, error) {
	if err != nil {
		return filemanager.CreatedFile{}, err
	}
	if len(result.CreatedFiles) != 1 {
		return filemanager.CreatedFile{}, errors.New("workspace created-file result is missing")
	}
	return result.CreatedFiles[0], nil
}
