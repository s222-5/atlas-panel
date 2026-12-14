package filemanager

import (
	"io"
	"os"
)

// Filesystem is the file manager contract used by HTTP handlers. In production
// Linux, each authenticated request uses a worker with that account's OS rights.
type Filesystem interface {
	Roots() []string
	Limits() Limits
	Resolve(string) (string, error)
	List(string, string, string) ([]Entry, error)
	ListTrash() ([]Entry, error)
	TrashDir() string
	Trash(string) (string, error)
	Restore(string, string) (string, error)
	EmptyTrash() (int, error)
	Tree(string, int, int) ([]*TreeNode, error)
	Stat(string) (Entry, error)
	Read(string, int64) ([]byte, bool, error)
	Write(string, []byte) (bool, *Capture, error)
	Mkdir(string) error
	Rename(string, string) error
	Copy(string, string) error
	CopyWithDigest(string, string) (CreatedFile, error)
	CopyTree(string, string) ([]string, error)
	CopyTreeWithDigests(string, string) ([]CreatedFile, error)
	Delete(string) (*Capture, error)
	Chmod(string, os.FileMode) error
	Chown(string, int, int) error
	Search(string, string, int) ([]Entry, error)
	ArchiveList(string) ([]ArchiveEntry, error)
	CreateZip(string, []string) error
	CreateZipWithDigest(string, []string) (CreatedFile, error)
	ExtractMembers(string, string, []string) ([]string, error)
	ExtractMembersWithDigests(string, string, []string) ([]CreatedFile, error)
	FinalizeUpload(string, string, string, io.Reader, ConflictPolicy, bool) (string, bool, *Capture, bool, error)
	Open(string) (*os.File, os.FileInfo, error)
	WriteZipStream(io.Writer, []string) (int, int64, error)
}
