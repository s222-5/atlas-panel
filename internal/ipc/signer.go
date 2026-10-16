package ipc

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// maxClockSkew is the allowed difference between a request timestamp and the
// helper's local clock. It bounds replay windows for captured messages.
const maxClockSkew = 60 * time.Second

// Common verification errors.
var (
	ErrBadMAC       = errors.New("ipc: message authentication failed")
	ErrStaleMessage = errors.New("ipc: request timestamp outside allowed window")
	ErrNoKey        = errors.New("ipc: empty signing key")
)

// Signer signs and verifies IPC requests with HMAC-SHA256.
type Signer struct {
	key []byte
}

// NewSigner creates a Signer from a raw key (at least 32 bytes recommended).
func NewSigner(key []byte) (*Signer, error) {
	if len(key) == 0 {
		return nil, ErrNoKey
	}
	k := make([]byte, len(key))
	copy(k, key)
	return &Signer{key: k}, nil
}

// mac computes the HMAC over the request with the MAC field cleared, so both
// sides can reproduce identical bytes with encoding/json's deterministic
// marshaling.
func (s *Signer) mac(req *Request) string {
	saved := req.MAC
	req.MAC = ""
	data, err := json.Marshal(req)
	req.MAC = saved
	if err != nil {
		return ""
	}
	h := hmac.New(sha256.New, s.key)
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// Sign stamps the request with the current time and its MAC.
func (s *Signer) Sign(req *Request, now time.Time) {
	req.Timestamp = now.UTC()
	req.MAC = s.mac(req)
}

// Verify checks the MAC and freshness of a received request.
func (s *Signer) Verify(req *Request) error {
	if len(s.key) == 0 {
		return ErrNoKey
	}
	expected := s.mac(req)
	got := []byte(req.MAC)
	want := []byte(expected)
	if len(got) != len(want) || !hmac.Equal(got, want) {
		return ErrBadMAC
	}
	// Only after the MAC is proven do we trust the timestamp.
	if req.Timestamp.IsZero() {
		return ErrStaleMessage
	}
	skew := time.Since(req.Timestamp)
	if skew < 0 {
		skew = -skew
	}
	if skew > maxClockSkew {
		return ErrStaleMessage
	}
	return nil
}

// LoadKey reads a 32-byte hex signing key from path without creating it.
// The unprivileged panel owns the data directory and creates the key via
// LoadOrCreateKey; the root helper must only ever read it, otherwise a
// helper-starts-first boot race would leave a root-owned key file the panel
// cannot read.
func LoadKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ipc: read key: %w", err)
	}
	key, err := hex.DecodeString(string(data))
	if err != nil || len(key) < 32 {
		return nil, fmt.Errorf("ipc: invalid key file %s", path)
	}
	return key, nil
}

// LoadOrCreateKey reads a 32-byte hex signing key from path, creating it with
// restrictive permissions on first run.
func LoadOrCreateKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		key, err := hex.DecodeString(string(data))
		if err != nil || len(key) < 32 {
			return nil, fmt.Errorf("ipc: invalid key file %s", path)
		}
		return key, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("ipc: read key: %w", err)
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("ipc: generate key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("ipc: key dir: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(hex.EncodeToString(key)), 0600); err != nil {
		return nil, fmt.Errorf("ipc: write key: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, fmt.Errorf("ipc: install key: %w", err)
	}
	return key, nil
}
