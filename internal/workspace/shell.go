package workspace

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/ipc"
	"github.com/atlas-panel/atlas/internal/terminal"
)

const maxShellInput = 1 << 20

type Shell struct {
	conn *net.UnixConn
	send sync.Mutex
}

func (c *Client) OpenShell(ctx context.Context, id, username string) (*Shell, error) {
	conn, err := c.ipc.Open(ctx, ipc.RequestMeta{UserID: id, Username: username}, shellRequest)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 1 {
		conn.Close()
		return nil, errors.New("workspace shell could not start")
	}
	_ = conn.SetReadDeadline(time.Time{})
	return &Shell{conn: conn}, nil
}

func (s *Shell) Read(p []byte) (int, error) { return s.conn.Read(p) }
func (s *Shell) Close() error               { return s.conn.Close() }

func (s *Shell) Write(p []byte) (int, error) {
	if len(p) > maxShellInput {
		return 0, errors.New("terminal input too large")
	}
	if err := s.writeFrame(0, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *Shell) Resize(size terminal.Winsize) error {
	var payload [4]byte
	binary.BigEndian.PutUint16(payload[:2], size.Rows)
	binary.BigEndian.PutUint16(payload[2:], size.Cols)
	return s.writeFrame(1, payload[:])
}

func (s *Shell) writeFrame(kind byte, payload []byte) error {
	s.send.Lock()
	defer s.send.Unlock()
	var header [5]byte
	header[0] = kind
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	buffers := net.Buffers{header[:], payload}
	_, err := buffers.WriteTo(s.conn)
	return err
}

func ServeShell(conn *net.UnixConn) error {
	session, err := terminal.NewCommandSession([]string{"/bin/bash", "-l"}, nil, terminal.Winsize{Rows: 24, Cols: 80})
	if err != nil {
		return err
	}
	defer session.Close()
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}
	go func() {
		_, _ = io.Copy(conn, session)
		_ = conn.CloseRead()
	}()
	var header [5]byte
	for {
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return nil
		}
		size := binary.BigEndian.Uint32(header[1:])
		if size > maxShellInput {
			return errors.New("workspace shell input too large")
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(conn, payload); err != nil {
			return err
		}
		switch {
		case header[0] == 0:
			if _, err := session.Write(payload); err != nil {
				return err
			}
		case header[0] == 1 && len(payload) == 4:
			_ = session.Resize(terminal.Winsize{
				Rows: binary.BigEndian.Uint16(payload[:2]), Cols: binary.BigEndian.Uint16(payload[2:]),
			})
		default:
			return errors.New("invalid workspace shell frame")
		}
	}
}
