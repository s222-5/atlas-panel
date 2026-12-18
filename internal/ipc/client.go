package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

// Client sends signed typed requests to the helper process.
type Client struct {
	path   string
	signer *Signer
}

// NewClient creates a helper IPC client.
func NewClient(path string, key []byte) (*Client, error) {
	signer, err := NewSigner(key)
	if err != nil {
		return nil, err
	}
	return &Client{path: path, signer: signer}, nil
}

// ErrHelperUnavailable is returned when the helper socket cannot be reached.
var ErrHelperUnavailable = errors.New("ipc: helper unavailable")

// Call performs one request/response round trip. meta identifies the panel
// user making the request; the response payload is decoded into out when the
// request succeeded.
func (c *Client) Call(ctx context.Context, meta RequestMeta, t Type, payload any, out any) error {
	conn, resp, err := c.connect(ctx, meta, t, payload, false)
	if err != nil {
		return err
	}
	defer conn.Close()
	if out != nil && len(resp.Payload) != 0 {
		if err := json.Unmarshal(resp.Payload, out); err != nil {
			return fmt.Errorf("ipc: decode payload: %w", err)
		}
	}
	return nil
}

// Open starts an authenticated stream. The caller owns the connection.
func (c *Client) Open(ctx context.Context, meta RequestMeta, t Type) (*net.UnixConn, error) {
	conn, _, err := c.connect(ctx, meta, t, nil, true)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func (c *Client) connect(ctx context.Context, meta RequestMeta, t Type, payload any, stream bool) (*net.UnixConn, *Response, error) {
	req := &Request{
		ID:       models.GenerateID(),
		Type:     t,
		UserID:   meta.UserID,
		Username: meta.Username,
		RootMode: meta.RootMode,
	}
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, nil, fmt.Errorf("ipc: marshal payload: %w", err)
		}
		req.Payload = b
	}
	c.signer.Sign(req, time.Now())

	data, err := json.Marshal(req)
	if err != nil {
		return nil, nil, fmt.Errorf("ipc: marshal request: %w", err)
	}
	data = append(data, '\n')

	d := net.Dialer{}
	raw, err := d.DialContext(ctx, "unix", c.path)
	if err != nil {
		return nil, nil, ErrHelperUnavailable
	}
	conn := raw.(*net.UnixConn)
	keep := false
	defer func() {
		if !keep {
			_ = conn.Close()
		}
	}()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

	if _, err := conn.Write(data); err != nil {
		return nil, nil, fmt.Errorf("ipc: write: %w", err)
	}

	var line []byte
	if stream {
		line, err = readStreamAck(conn)
	} else {
		line, err = bufio.NewReader(conn).ReadBytes('\n')
	}
	if err != nil {
		return nil, nil, fmt.Errorf("ipc: read: %w", err)
	}

	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, nil, fmt.Errorf("ipc: decode response: %w", err)
	}
	if resp.ID != req.ID {
		return nil, nil, errors.New("ipc: response id mismatch")
	}
	if !resp.OK {
		return nil, nil, fmt.Errorf("ipc: helper error: %s", resp.Error)
	}
	keep = true
	return conn, &resp, nil
}

// readStreamAck consumes only the acknowledgement. The worker may start
// emitting stream data immediately afterwards.
func readStreamAck(r io.Reader) ([]byte, error) {
	var line []byte
	var next [1]byte
	for len(line) < 4096 {
		if _, err := io.ReadFull(r, next[:]); err != nil {
			return nil, err
		}
		if next[0] == '\n' {
			return line, nil
		}
		line = append(line, next[0])
	}
	return nil, errors.New("ipc: stream acknowledgement too large")
}

// RequestMeta carries the identity of the panel user behind a request.
type RequestMeta struct {
	UserID   string
	Username string
	RootMode bool
}
