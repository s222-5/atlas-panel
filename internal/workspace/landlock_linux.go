//go:build linux

package workspace

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/undo"
	"golang.org/x/sys/unix"
)

// restrictWorkspace runs on the one OS thread that performs the job. Linux
// 6.2 / Landlock ABI 3 introduced truncate support and is the minimum here.
func restrictWorkspace(home string) error {
	abi, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 || abi < 3 {
		return errors.New("workspace file operations require Linux Landlock ABI 3 or newer")
	}
	const allowed = unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR |
		unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_TRUNCATE |
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
		unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_REG |
		unix.LANDLOCK_ACCESS_FS_MAKE_SYM | unix.LANDLOCK_ACCESS_FS_REFER
	rights := uint64(allowed | unix.LANDLOCK_ACCESS_FS_EXECUTE |
		unix.LANDLOCK_ACCESS_FS_MAKE_CHAR | unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_FIFO | unix.LANDLOCK_ACCESS_FS_MAKE_SOCK)
	ruleset, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&rights)), unsafe.Sizeof(rights), 0)
	if errno != 0 {
		return fmt.Errorf("create workspace ruleset: %w", errno)
	}
	defer unix.Close(int(ruleset))
	homeFD, err := unix.Open(home, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(homeFD)
	rule := unix.LandlockPathBeneathAttr{Allowed_access: allowed, Parent_fd: int32(homeFD)}
	_, _, errno = unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, ruleset,
		unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&rule)), 0, 0, 0)
	if errno != 0 {
		return fmt.Errorf("add workspace rule: %w", errno)
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	_, _, errno = unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, ruleset, 0, 0)
	if errno != 0 {
		return fmt.Errorf("enforce workspace rule: %w", errno)
	}
	return nil
}

func renameNoReplace(from, to string) error {
	err := filemanager.RenameNoReplace(from, to)
	if errors.Is(err, unix.EEXIST) {
		return &undo.ConflictError{Conflict: &undo.Conflict{
			Type: undo.ConflictReplacedSince, Message: "the destination already exists",
		}}
	}
	return err
}
