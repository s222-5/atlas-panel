// Package transfer implements resumable file upload sessions (design doc
// §8.3): chunked uploads, resume support, SHA-256 integrity verification and
// overwrite/rename/skip conflict policies.
//
// Sessions live in memory and stage their bytes in a temporary directory, so
// an interrupted transfer never leaves partial files in the managed roots.
package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Errors mapped to HTTP statuses by the server layer.
var (
	ErrSessionNotFound = errors.New("transfer: upload session not found")
	ErrSessionExpired  = errors.New("transfer: upload session expired")
	ErrSizeMismatch    = errors.New("transfer: size mismatch")
	ErrHashMismatch    = errors.New("transfer: sha256 mismatch")
	ErrChunkRange      = errors.New("transfer: chunk out of range")
	ErrAlreadyDone     = errors.New("transfer: session already completed")
	ErrBadRequest      = errors.New("transfer: invalid request")
)

// DefaultChunkSize is used when the client does not request a specific one.
const DefaultChunkSize int64 = 4 << 20 // 4 MiB

// MaxChunkSize bounds a single chunk payload.
const MaxChunkSize int64 = 16 << 20 // 16 MiB

// Session describes one in-flight upload.
type Session struct {
	ID        string
	UserID    string
	Dir       string // destination directory (absolute, validated by the caller)
	Name      string // file name inside Dir
	RelPath   string // optional relative path (folder uploads)
	TotalSize int64
	Received  int64
	ChunkSize int64
	Hash      string // expected sha256 (hex), may be empty
	Conflict  string // overwrite | rename | skip
	CreatedAt time.Time
	UpdatedAt time.Time
	Completed bool
	Skipped   bool
	FinalPath string
	TempPath  string
	chunks    []chunkRecord
}

// chunkRecord tracks which byte ranges already arrived.
type chunkRecord struct {
	Offset int64
	Length int64
}

// Store keeps upload sessions in memory and stages their bytes on disk.
type Store struct {
	mu       sync.Mutex
	sessions map[string]*Session
	tempDir  string
	ttl      time.Duration
}

// NewStore creates a session store staging files under tempDir.
func NewStore(tempDir string, ttl time.Duration) (*Store, error) {
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return nil, fmt.Errorf("transfer: create temp dir: %w", err)
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Store{
		sessions: make(map[string]*Session),
		tempDir:  tempDir,
		ttl:      ttl,
	}, nil
}

// TempDir returns the staging directory.
func (s *Store) TempDir() string { return s.tempDir }

// Create registers a new session. The staging file is created empty; bytes
// are appended by WriteChunk.
func (s *Store) Create(id, userID, dir, name, relPath string, totalSize int64,
	chunkSize int64, hash, conflict string) (*Session, error) {
	if id == "" || name == "" {
		return nil, ErrBadRequest
	}
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}
	if chunkSize > MaxChunkSize {
		return nil, ErrBadRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[id]; ok {
		return nil, fmt.Errorf("transfer: duplicate session id")
	}
	tempPath := filepath.Join(s.tempDir, id+".part")
	f, err := os.OpenFile(tempPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("transfer: create staging file: %w", err)
	}
	f.Close()
	now := time.Now()
	sess := &Session{
		ID: id, UserID: userID, Dir: dir, Name: name, RelPath: relPath,
		TotalSize: totalSize, ChunkSize: chunkSize, Hash: hash,
		Conflict: conflict, CreatedAt: now, UpdatedAt: now, TempPath: tempPath,
	}
	s.sessions[id] = sess
	return sess.clone(), nil
}

// Get returns a copy of a session (not found / expired errors).
func (s *Store) Get(id, userID string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, ErrSessionNotFound
	}
	if s.expired(sess) {
		delete(s.sessions, id)
		os.Remove(sess.TempPath)
		return nil, ErrSessionExpired
	}
	if userID != "" && sess.UserID != "" && sess.UserID != userID {
		return nil, ErrSessionNotFound
	}
	return sess.clone(), nil
}

// clone returns a copy of the session (mutex-free snapshot).
func (s *Session) clone() *Session {
	c := *s
	c.chunks = append([]chunkRecord(nil), s.chunks...)
	return &c
}

// expired reports whether the session outlived the store TTL.
func (s *Store) expired(sess *Session) bool {
	return time.Since(sess.UpdatedAt) > s.ttl
}

// WriteChunk writes bytes at the given offset. Chunks must arrive
// sequentially (offset == received) so a corrupted resume cannot silently
// corrupt the file.
func (s *Store) WriteChunk(id, userID string, offset int64, r io.Reader, length int64) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, ErrSessionNotFound
	}
	if sess.Completed {
		return nil, ErrAlreadyDone
	}
	if userID != "" && sess.UserID != "" && sess.UserID != userID {
		return nil, ErrSessionNotFound
	}
	if offset < 0 || offset > sess.Received {
		return nil, ErrChunkRange
	}
	if length < 0 || length > MaxChunkSize {
		return nil, ErrBadRequest
	}
	if sess.TotalSize > 0 && offset+length > sess.TotalSize {
		return nil, ErrSizeMismatch
	}
	f, err := os.OpenFile(sess.TempPath, os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	n, err := io.Copy(f, r)
	if err != nil {
		return nil, err
	}
	if n != length {
		return nil, ErrSizeMismatch
	}
	sess.chunks = append(sess.chunks, chunkRecord{Offset: offset, Length: length})
	sess.Received = offset + length
	sess.UpdatedAt = time.Now()
	return sess.clone(), nil
}

// MissingRanges returns the byte ranges that still need to be uploaded
// (used by the client to resume an interrupted transfer).
func (s *Store) MissingRanges(id, userID string) ([][2]int64, error) {
	sess, err := s.Get(id, userID)
	if err != nil {
		return nil, err
	}
	covered := append([]chunkRecord(nil), sess.chunks...)
	sort.Slice(covered, func(i, j int) bool { return covered[i].Offset < covered[j].Offset })
	var out [][2]int64
	var cursor int64
	for _, c := range covered {
		if c.Offset > cursor {
			out = append(out, [2]int64{cursor, c.Offset - cursor})
		}
		if c.Offset+c.Length > cursor {
			cursor = c.Offset + c.Length
		}
	}
	if cursor < sess.TotalSize {
		out = append(out, [2]int64{cursor, sess.TotalSize - cursor})
	}
	return out, nil
}

// StagedFile opens the staging file for reading (verification / finalize).
func (s *Store) StagedFile(id string) (*os.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, ErrSessionNotFound
	}
	return os.Open(sess.TempPath)
}

// VerifyHash computes the sha256 of the staged file and compares it with the
// expected hash (when one was supplied). It returns the computed hash.
func (s *Store) VerifyHash(id, expected string) (string, error) {
	f, err := s.StagedFile(id)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if expected != "" && !equalFold(sum, expected) {
		return sum, ErrHashMismatch
	}
	return sum, nil
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// MarkCompleted flags a session as finished and returns its snapshot.
//
// The staged bytes have been moved into the managed roots by the caller, so
// the staging file is removed here — otherwise every completed upload would
// leak its full payload in the data directory until the process restarts.
func (s *Store) MarkCompleted(id, finalPath string, skipped bool) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, ErrSessionNotFound
	}
	sess.Completed = true
	sess.FinalPath = finalPath
	sess.Skipped = skipped
	sess.UpdatedAt = time.Now()
	os.Remove(sess.TempPath)
	return sess.clone(), nil
}

// Cancel removes a session and its staging file.
func (s *Store) Cancel(id, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return ErrSessionNotFound
	}
	if userID != "" && sess.UserID != "" && sess.UserID != userID {
		return ErrSessionNotFound
	}
	delete(s.sessions, id)
	os.Remove(sess.TempPath)
	return nil
}

// Cleanup drops expired sessions and their staging files. It also sweeps
// orphaned staging files (left behind by a crash or a restart) so the data
// directory cannot grow without bound. It returns the number of expired
// sessions removed.
func (s *Store) Cleanup() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for id, sess := range s.sessions {
		if s.expired(sess) {
			delete(s.sessions, id)
			os.Remove(sess.TempPath)
			removed++
		}
	}
	s.sweepOrphansLocked()
	return removed
}

// sweepOrphansLocked removes staging files that no live session refers to.
// It runs under the store lock.
func (s *Store) sweepOrphansLocked() {
	entries, err := os.ReadDir(s.tempDir)
	if err != nil {
		return
	}
	known := make(map[string]bool, len(s.sessions))
	for _, sess := range s.sessions {
		known[sess.TempPath] = true
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".part") {
			continue
		}
		full := filepath.Join(s.tempDir, name)
		if known[full] {
			continue
		}
		os.Remove(full)
	}
}

// List returns snapshots of all active sessions (for the UI queue).
func (s *Store) List() []*Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, sess.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}
