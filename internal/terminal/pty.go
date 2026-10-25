// Package terminal provides PTY-backed interactive shell sessions
// and pure-Go RFC 6455 WebSocket streaming for Atlas Panel.
package terminal

import (
	"errors"
	"os"
	"os/exec"
	"sync"
)

var (
	ErrClosed = errors.New("terminal: session closed")
)

// Winsize defines terminal rows and columns.
type Winsize struct {
	Rows uint16 `json:"rows"`
	Cols uint16 `json:"cols"`
}

// Session represents an active PTY shell instance.
type Session struct {
	ptm  *os.File
	cmd  *exec.Cmd
	mu   sync.Mutex
	done chan struct{}
}

// NewSession starts a shell under a pseudo-terminal.
func NewSession(shell string, env []string, size Winsize) (*Session, error) {
	if shell == "" || shell == "/usr/sbin/nologin" || shell == "/bin/false" {
		shell = os.Getenv("SHELL")
		if shell == "" || shell == "/usr/sbin/nologin" || shell == "/bin/false" {
			shell = "/bin/bash"
			if _, err := os.Stat(shell); err != nil {
				shell = "/bin/sh"
			}
		}
	}
	return NewCommandSession([]string{shell}, env, size)
}

// NewCommandSession starts an arbitrary command under a pseudo-terminal.
func NewCommandSession(args []string, env []string, size Winsize) (*Session, error) {
	if len(args) == 0 {
		return nil, errors.New("terminal: empty command")
	}

	cmd := exec.Command(args[0], args[1:]...)
	if len(env) > 0 {
		cmd.Env = env
	} else {
		cmd.Env = append(os.Environ(),
			"TERM=xterm-256color",
			"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		)
	}

	ptm, err := startPTY(cmd, size)
	if err != nil {
		return nil, err
	}

	s := &Session{
		ptm:  ptm,
		cmd:  cmd,
		done: make(chan struct{}),
	}

	go func() {
		_ = cmd.Wait()
		s.mu.Lock()
		select {
		case <-s.done:
		default:
			close(s.done)
		}
		s.mu.Unlock()
		_ = ptm.Close()
	}()

	return s, nil
}

// Read reads output emitted by the shell.
func (s *Session) Read(p []byte) (n int, err error) {
	return s.ptm.Read(p)
}

// Write writes user input to the shell stdin.
func (s *Session) Write(p []byte) (n int, err error) {
	return s.ptm.Write(p)
}

// Resize updates the terminal dimensions.
func (s *Session) Resize(size Winsize) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setWinsize(s.ptm, size)
}

// Done returns a channel that is closed when the shell process exits.
func (s *Session) Done() <-chan struct{} {
	return s.done
}

// Close terminates the shell and releases the PTY.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	select {
	case <-s.done:
	default:
		close(s.done)
	}

	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	if s.ptm != nil {
		return s.ptm.Close()
	}
	return nil
}
