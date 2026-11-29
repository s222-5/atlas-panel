//go:build linux

package terminal

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func startPTY(cmd *exec.Cmd, size Winsize) (*os.File, error) {
	ptm, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}

	// 1. Get slave PTY number (ptsname)
	ptn, err := unix.IoctlGetInt(int(ptm.Fd()), unix.TIOCGPTN)
	if err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("ioctl TIOCGPTN: %w", err)
	}

	// 2. Unlock slave (unlockpt)
	// TIOCSPTLCK expects a pointer to an int (lock = 0), not a raw integer.
	// Passing uintptr(0) via IoctlSetInt yields EFAULT (bad address).
	if err := unix.IoctlSetPointerInt(int(ptm.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("ioctl TIOCSPTLCK (unlockpt): %w", err)
	}

	ptsName := fmt.Sprintf("/dev/pts/%d", ptn)
	pts, err := os.OpenFile(ptsName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("open slave %s: %w", ptsName, err)
	}
	defer pts.Close()

	if size.Rows > 0 && size.Cols > 0 {
		_ = setWinsize(ptm, size)
	}

	cmd.Stdin = pts
	cmd.Stdout = pts
	cmd.Stderr = pts
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
	}

	if err := cmd.Start(); err != nil {
		// Fallback without Setctty if rejected by container/sandbox
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Setsid: true,
		}
		if err2 := cmd.Start(); err2 != nil {
			_ = ptm.Close()
			return nil, fmt.Errorf("cmd.Start: %w (fallback: %v)", err, err2)
		}
	}

	return ptm, nil
}

func setWinsize(f *os.File, size Winsize) error {
	ws := unix.Winsize{
		Row: size.Rows,
		Col: size.Cols,
	}
	return unix.IoctlSetWinsize(int(f.Fd()), unix.TIOCSWINSZ, &ws)
}
