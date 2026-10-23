package transfer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestChunkedUploadAndHash(t *testing.T) {
	s := newTestStore(t)
	payload := []byte("hello atlas transfer")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])

	sess, err := s.Create("s1", "u1", "/tmp", "a.bin", "", int64(len(payload)), 8, hash, "overwrite")
	if err != nil {
		t.Fatal(err)
	}
	if sess.ChunkSize != 8 {
		t.Fatalf("chunk size = %d", sess.ChunkSize)
	}
	off := int64(0)
	for off < int64(len(payload)) {
		end := off + 8
		if end > int64(len(payload)) {
			end = int64(len(payload))
		}
		if _, err := s.WriteChunk("s1", "u1", off,
			bytes.NewReader(payload[off:end]), end-off); err != nil {
			t.Fatalf("chunk at %d: %v", off, err)
		}
		off = end
	}
	got, err := s.VerifyHash("s1", hash)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got != hash {
		t.Fatalf("hash = %s want %s", got, hash)
	}
}

func TestHashMismatch(t *testing.T) {
	s := newTestStore(t)
	wrong := sha256.Sum256([]byte("other"))
	if _, err := s.WriteChunk("s1", "u1", 0, bytes.NewReader(nil), 0); err == nil {
		t.Fatal("expected an error for an unknown session")
	}
	sess, err := s.Create("s2", "u1", "/tmp", "a.bin", "", 3, 8, hex.EncodeToString(wrong[:]), "overwrite")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteChunk("s2", "u1", 0, bytes.NewReader([]byte("abc")), 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyHash("s2", sess.Hash); err != ErrHashMismatch {
		t.Fatalf("expected hash mismatch, got %v", err)
	}
}

func TestChunkOutOfRangeRejected(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Create("s3", "u1", "/tmp", "a.bin", "", 10, 4, "", "overwrite"); err != nil {
		t.Fatal(err)
	}
	// A gap in the byte stream is rejected (sequential chunks only).
	if _, err := s.WriteChunk("s3", "u1", 4, bytes.NewReader([]byte("abcd")), 4); err != ErrChunkRange {
		t.Fatalf("expected chunk range error, got %v", err)
	}
	if _, err := s.WriteChunk("s3", "u1", 0, bytes.NewReader([]byte("abcd")), 4); err != nil {
		t.Fatal(err)
	}
	// Writing past the declared total size is rejected.
	if _, err := s.WriteChunk("s3", "u1", 4, bytes.NewReader([]byte("abcdefg")), 7); err != ErrSizeMismatch {
		t.Fatalf("expected size mismatch, got %v", err)
	}
}

func TestSessionOwnershipAndCancel(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Create("s4", "owner", "/tmp", "a.bin", "", 1, 4, "", "overwrite"); err != nil {
		t.Fatal(err)
	}
	// Another user cannot read the session.
	if _, err := s.Get("s4", "other"); err != ErrSessionNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
	if err := s.Cancel("s4", "other"); err != ErrSessionNotFound {
		t.Fatalf("expected not found on cancel, got %v", err)
	}
	if err := s.Cancel("s4", "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("s4", "owner"); err != ErrSessionNotFound {
		t.Fatalf("expected not found after cancel, got %v", err)
	}
}

func TestMissingRanges(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Create("s5", "u1", "/tmp", "a.bin", "", 10, 4, "", "overwrite"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteChunk("s5", "u1", 0, bytes.NewReader([]byte("abcd")), 4); err != nil {
		t.Fatal(err)
	}
	missing, err := s.MissingRanges("s5", "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0][0] != 4 || missing[0][1] != 6 {
		t.Fatalf("missing = %v", missing)
	}
}

// TestMarkCompletedRemovesStagingFile guards against a data-directory leak:
// once the bytes have been moved into the managed roots, the staged copy must
// not survive.
func TestMarkCompletedRemovesStagingFile(t *testing.T) {
	s := newTestStore(t)
	sess, err := s.Create("s6", "u1", "/tmp", "a.bin", "", 4, 4, "", "overwrite")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteChunk("s6", "u1", 0, bytes.NewReader([]byte("abcd")), 4); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sess.TempPath); err != nil {
		t.Fatalf("staging file should exist before completion: %v", err)
	}
	completed, err := s.MarkCompleted("s6", "/tmp/a.bin", false)
	if err != nil {
		t.Fatal(err)
	}
	if !completed.Completed {
		t.Fatal("session should be marked completed")
	}
	if _, err := os.Stat(sess.TempPath); !os.IsNotExist(err) {
		t.Fatalf("staging file should be removed after completion, stat err = %v", err)
	}
}

// TestCleanupRemovesExpiredSessionsAndOrphans covers the maintenance path:
// expired sessions are dropped and staging files that no live session owns
// (for example after a crash) are swept away.
func TestCleanupRemovesExpiredSessionsAndOrphans(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.Create("s7", "u1", "/tmp", "a.bin", "", 4, 4, "", "overwrite")
	if err != nil {
		t.Fatal(err)
	}
	// An orphan: a staging file with no matching session.
	orphan := filepath.Join(dir, "orphan.part")
	if err := os.WriteFile(orphan, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A file that is not a staging file must not be touched.
	keep := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(keep, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}

	time.Sleep(20 * time.Millisecond) // let the session expire

	if n := s.Cleanup(); n != 1 {
		t.Fatalf("cleanup removed %d sessions, want 1", n)
	}
	if _, err := os.Stat(sess.TempPath); !os.IsNotExist(err) {
		t.Fatalf("expired staging file should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan staging file should be swept, stat err = %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("non-staging file should be left alone: %v", err)
	}
}

// TestCleanupKeepsLiveSessionStaging makes sure the sweep never removes the
// staging file of a session that is still in progress.
func TestCleanupKeepsLiveSessionStaging(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.Create("s8", "u1", "/tmp", "a.bin", "", 4, 4, "", "overwrite")
	if err != nil {
		t.Fatal(err)
	}
	if n := s.Cleanup(); n != 0 {
		t.Fatalf("cleanup removed %d live sessions, want 0", n)
	}
	if _, err := os.Stat(sess.TempPath); err != nil {
		t.Fatalf("live staging file must survive cleanup: %v", err)
	}
}
