package terminal

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
)

const (
	wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

	OpcodeText   = 0x1
	OpcodeBinary = 0x2
	OpcodeClose  = 0x8
	OpcodePing   = 0x9
	OpcodePong   = 0xA
)

// Conn wraps a hijacked network connection with RFC 6455 frame reading/writing.
type Conn struct {
	netConn net.Conn
	br      *bufio.Reader
	bw      *bufio.Writer
	mu      sync.Mutex
	closed  bool
}

// Upgrade upgrades the HTTP request to a WebSocket connection.
func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, errors.New("missing Sec-WebSocket-Key")
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("server does not support hijacking")
	}

	netConn, brw, err := hj.Hijack()
	if err != nil {
		return nil, fmt.Errorf("hijack: %w", err)
	}

	h := sha1.New()
	h.Write([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))

	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"

	if _, err := brw.WriteString(resp); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if err := brw.Flush(); err != nil {
		_ = netConn.Close()
		return nil, err
	}

	return &Conn{
		netConn: netConn,
		br:      brw.Reader,
		bw:      brw.Writer,
	}, nil
}

// ReadMessage reads one full message (text or binary). Ping frames are handled
// by sending Pong automatically.
func (c *Conn) ReadMessage() (int, []byte, error) {
	for {
		header := make([]byte, 2)
		if _, err := io.ReadFull(c.br, header); err != nil {
			return 0, nil, err
		}

		opcode := int(header[0] & 0x0F)
		masked := (header[1] & 0x80) != 0
		length := uint64(header[1] & 0x7F)

		if length == 126 {
			ext := make([]byte, 2)
			if _, err := io.ReadFull(c.br, ext); err != nil {
				return 0, nil, err
			}
			length = uint64(binary.BigEndian.Uint16(ext))
		} else if length == 127 {
			ext := make([]byte, 8)
			if _, err := io.ReadFull(c.br, ext); err != nil {
				return 0, nil, err
			}
			length = binary.BigEndian.Uint64(ext)
		}

		if !masked || length > 1<<20 || header[0]&0x70 != 0 {
			return 0, nil, errors.New("invalid or oversized WebSocket frame")
		}
		var maskKey []byte
		if masked {
			maskKey = make([]byte, 4)
			if _, err := io.ReadFull(c.br, maskKey); err != nil {
				return 0, nil, err
			}
		}

		payload := make([]byte, length)
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return 0, nil, err
		}

		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}

		switch opcode {
		case OpcodePing:
			_ = c.WriteMessage(OpcodePong, payload)
			continue
		case OpcodePong:
			continue
		case OpcodeClose:
			_ = c.Close()
			return OpcodeClose, nil, io.EOF
		case OpcodeText, OpcodeBinary:
			return opcode, payload, nil
		}
	}
}

// WriteMessage sends an unmasked RFC 6455 frame to the client.
func (c *Conn) WriteMessage(opcode int, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return net.ErrClosed
	}

	length := len(data)
	var header []byte

	if length <= 125 {
		header = []byte{byte(0x80 | opcode), byte(length)}
	} else if length <= 65535 {
		header = make([]byte, 4)
		header[0] = byte(0x80 | opcode)
		header[1] = 126
		binary.BigEndian.PutUint16(header[2:], uint16(length))
	} else {
		header = make([]byte, 10)
		header[0] = byte(0x80 | opcode)
		header[1] = 127
		binary.BigEndian.PutUint64(header[2:], uint64(length))
	}

	if _, err := c.bw.Write(header); err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := c.bw.Write(data); err != nil {
			return err
		}
	}
	return c.bw.Flush()
}

// Close closes the underlying network connection.
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	return c.netConn.Close()
}
