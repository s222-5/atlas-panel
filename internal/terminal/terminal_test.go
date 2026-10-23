package terminal

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

func TestTerminalPTYEcho(t *testing.T) {
	sess, err := NewSession("", []string{"TERM=xterm-256color", "PATH=/bin:/usr/bin"}, Winsize{Rows: 24, Cols: 80})
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}
	defer sess.Close()

	// Send an echo command to the shell
	cmd := "echo ATLAS_PTY_OK\n"
	if _, err := sess.Write([]byte(cmd)); err != nil {
		t.Fatalf("Write to session failed: %v", err)
	}

	buf := make([]byte, 1024)
	var output bytes.Buffer

	// Read until our token is found or timeout
	deadline := time.Now().Add(3 * time.Second)
	found := false

	for time.Now().Before(deadline) {
		n, err := sess.Read(buf)
		if n > 0 {
			output.Write(buf[:n])
			if strings.Contains(output.String(), "ATLAS_PTY_OK") {
				found = true
				break
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}

	if !found {
		t.Fatalf("expected ATLAS_PTY_OK in output, got: %q", output.String())
	}
}
