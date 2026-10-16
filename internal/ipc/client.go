package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
			return fmt.Errorf("ipc: marshal payload: %w", err)
		}
		req.Payload = b
	}
	c.signer.Sign(req, time.Now())

	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("ipc: marshal request: %w", err)
	}
	data = append(data, '\n')

	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "unix", c.path)
	if err != nil {
		return ErrHelperUnavailable
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

	if _, err := conn.Write(data); err != nil {
		return fmt.Errorf("ipc: write: %w", err)
	}

	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("ipc: read: %w", err)
	}

	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return fmt.Errorf("ipc: decode response: %w", err)
	}
	if resp.ID != req.ID {
		return errors.New("ipc: response id mismatch")
	}
	if !resp.OK {
		return fmt.Errorf("ipc: helper error: %s", resp.Error)
	}
	if out != nil && len(resp.Payload) > 0 {
		if err := json.Unmarshal(resp.Payload, out); err != nil {
			return fmt.Errorf("ipc: decode payload: %w", err)
		}
	}
	return nil
}

// RequestMeta carries the identity of the panel user behind a request.
type RequestMeta struct {
	UserID   string
	Username string
	RootMode bool
}
