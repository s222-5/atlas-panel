//go:build darwin

package terminal

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func startPTY(cmd *exec.Cmd, size Winsize) (*os.File, error) {
	ptm, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}

	fd := int(ptm.Fd())

	// 1. Grantpt via TIOCPTYGRANT
	if err := ioctl(fd, unix.TIOCPTYGRANT, 0); err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("ioctl TIOCPTYGRANT: %w", err)
	}

	// 2. Unlockpt via TIOCPTYUNLK
	if err := ioctl(fd, unix.TIOCPTYUNLK, 0); err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("ioctl TIOCPTYUNLK: %w", err)
	}

	// 3. Ptsname via TIOCPTYGNAME
	buf := make([]byte, 128)
	if err := ioctl(fd, unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&buf[0]))); err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("ioctl TIOCPTYGNAME: %w", err)
	}

	ptsName := string(buf[:bytes.IndexByte(buf, 0)])
	pts, err := os.OpenFile(ptsName, os.O_RDWR, 0)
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
		_ = ptm.Close()
		return nil, fmt.Errorf("cmd.Start: %w", err)
	}

	return ptm, nil
}

func ioctl(fd int, req uint, arg uintptr) error {
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(req), arg)
	if err != 0 {
		return err
	}
	return nil
}

func setWinsize(f *os.File, size Winsize) error {
	ws := unix.Winsize{
		Row: size.Rows,
		Col: size.Cols,
	}
	return unix.IoctlSetWinsize(int(f.Fd()), unix.TIOCSWINSZ, &ws)
}
