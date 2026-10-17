package db

import (
	"errors"
	"testing"
)

func TestAcquireDataDirLock(t *testing.T) {
	dir := t.TempDir()

	first, err := AcquireDataDirLock(dir)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}

	// A separate open + flock conflicts with the held lock even inside the
	// same process (flock is per open file description).
	if _, err := AcquireDataDirLock(dir); !errors.Is(err, ErrDataLocked) {
		t.Fatalf("second acquire: got %v, want ErrDataLocked", err)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("release: %v", err)
	}

	re, err := AcquireDataDirLock(dir)
	if err != nil {
		t.Fatalf("reacquire after release: %v", err)
	}
	if err := re.Close(); err != nil {
		t.Fatalf("release again: %v", err)
	}

	// Unrelated data directories must not interfere with each other.
	other := t.TempDir()
	o, err := AcquireDataDirLock(other)
	if err != nil {
		t.Fatalf("independent dir: %v", err)
	}
	o.Close()
}
