package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/readiness"
)

// maxRequestBytes caps a single request line to protect the helper from
// unbounded memory use.
const maxRequestBytes = 1 << 20 // 1 MiB

// Handler processes one verified request and returns a JSON-serializable
// payload (or an error, which is reported to the panel without details that
// could leak root-side information).
type Handler func(ctx context.Context, req *Request) (any, error)

// StreamHandler takes over a verified connection after the client receives its acknowledgement.
type StreamHandler func(context.Context, *Request, *net.UnixConn)

// Server listens on a Unix socket and dispatches authenticated typed
// requests to registered handlers. It serves exactly one request per
// connection, which keeps the protocol simple and stateless.
type Server struct {
	path   string
	signer *Signer

	mu       sync.RWMutex
	handlers map[Type]Handler
	streams  map[Type]StreamHandler

	ln net.Listener
}

// NewServer creates a helper IPC server bound to path.
func NewServer(path string, key []byte) (*Server, error) {
	signer, err := NewSigner(key)
	if err != nil {
		return nil, err
	}
	return &Server{
		path:     path,
		signer:   signer,
		handlers: make(map[Type]Handler),
		streams:  make(map[Type]StreamHandler),
	}, nil
}

func (s *Server) RegisterStream(t Type, h StreamHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams[t] != nil || s.handlers[t] != nil {
		panic(fmt.Sprintf("ipc: handler already registered for %q", t))
	}
	s.streams[t] = h
}

// Register makes a handler available for the given request type.
// Registering the same type twice is a programming error.
func (s *Server) Register(t Type, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handlers[t] != nil || s.streams[t] != nil {
		panic(fmt.Sprintf("ipc: handler already registered for %q", t))
	}
	s.handlers[t] = h
}

// ListenAndServe accepts requests until ctx is cancelled. Stale sockets from
// a previous run are removed. The listener is closed on return so the socket
// file is released.
func (s *Server) ListenAndServe(ctx context.Context) error {
	if err := os.MkdirAll(dirOf(s.path), 0755); err != nil {
		return fmt.Errorf("ipc: socket dir: %w", err)
	}
	// Remove a stale socket or file left by a previous run.
	if _, err := os.Stat(s.path); err == nil {
		_ = os.Remove(s.path)
	}

	ln, err := net.Listen("unix", s.path)
	if err != nil {
		return fmt.Errorf("ipc: listen %s: %w", s.path, err)
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()

	if err := os.Chmod(s.path, 0660); err != nil {
		ln.Close()
		return fmt.Errorf("ipc: chmod socket: %w", err)
	}
	if err := readiness.Ready(); err != nil {
		ln.Close()
		return fmt.Errorf("ipc: notify: %w", err)
	}

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	var wg sync.WaitGroup
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				wg.Wait()
				_ = os.Remove(s.path)
				return nil
			}
			return fmt.Errorf("ipc: accept: %w", err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.handleConn(ctx, conn)
		}()
	}
}

// handleConn reads one signed request, dispatches it, and writes one response.
func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	line, err := bufio.NewReader(io.LimitReader(conn, maxRequestBytes)).ReadBytes('\n')
	if err != nil {
		return
	}

	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	if err := s.signer.Verify(&req); err != nil {
		log.Printf("ipc: rejected request from %s: %v", conn.RemoteAddr(), err)
		s.writeResponse(conn, &Response{ID: req.ID, OK: false, Error: "unauthorized"})
		return
	}

	s.mu.RLock()
	h, ok := s.handlers[req.Type]
	stream := s.streams[req.Type]
	s.mu.RUnlock()

	if stream != nil {
		s.writeResponse(conn, &Response{ID: req.ID, OK: true})
		_ = conn.SetDeadline(time.Time{})
		stream(ctx, &req, conn.(*net.UnixConn))
		return
	}

	resp := &Response{ID: req.ID}
	if !ok {
		resp.Error = fmt.Sprintf("unknown request type %q", req.Type)
	} else {
		payload, herr := h(ctx, &req)
		if herr != nil {
			resp.Error = herr.Error()
		} else {
			resp.OK = true
			if payload != nil {
				if b, mErr := json.Marshal(payload); mErr == nil {
					resp.Payload = b
				}
			}
		}
	}
	s.writeResponse(conn, resp)
}

func (s *Server) writeResponse(conn net.Conn, resp *Response) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	data = append(data, '\n')
	_, _ = conn.Write(data)
}

// Path returns the socket path.
func (s *Server) Path() string { return s.path }

// dirOf returns the directory portion of a socket path.
func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}
