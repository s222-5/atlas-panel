package db

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ErrDataLocked reports that another process already holds the data
// directory lock: a running panel (which keeps every JSON collection in
// memory and rewrites whole files on each mutation) or a rescue run in
// progress.
var ErrDataLocked = errors.New("db: data directory locked by another atlas-panel process")

// AcquireDataDirLock takes an exclusive, non-blocking flock on
// <dataDir>/panel.lock and returns the held lock file. Closing the file (or
// the process dying) releases the lock, so a crash can never leave a stale
// lock behind.
//
// The panel holds the lock for its whole lifetime; the rescue CLI holds it
// for the duration of a recovery. This gives the two writers mutual
// exclusion: without it, rescuing against a live panel would be silently
// clobbered by the panel's next full-file flush — revoked sessions would
// come back, the RECOVERY_RESET audit entry would vanish, and the new
// password would never become visible to the panel.
func AcquireDataDirLock(dataDir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dataDir, "panel.lock"),
		os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("db: lock file: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrDataLocked
		}
		return nil, fmt.Errorf("db: flock: %w", err)
	}
	return f, nil
}
