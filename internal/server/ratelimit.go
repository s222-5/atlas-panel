package server

import (
	"sync"
	"time"
)

// loginLimiter implements the lockout after repeated failed logins
// (design doc §8.1). It is keyed by client IP + username.
type loginLimiter struct {
	mu       sync.Mutex
	maxFails int
	window   time.Duration
	lockout  time.Duration
	entries  map[string]*limitEntry
}

type limitEntry struct {
	fails       int
	firstFail   time.Time
	lockedUntil time.Time
}

func newLoginLimiter(maxFails int, window, lockout time.Duration) *loginLimiter {
	return &loginLimiter{
		maxFails: maxFails,
		window:   window,
		lockout:  lockout,
		entries:  make(map[string]*limitEntry),
	}
}

// allowed reports whether a login attempt may proceed. When locked it also
// returns how long the caller should wait.
func (l *loginLimiter) allowed(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[key]
	if !ok {
		return true, 0
	}
	now := time.Now()
	if now.Before(e.lockedUntil) {
		return false, e.lockedUntil.Sub(now)
	}
	// Reset the window if it has passed since the first failure.
	if now.Sub(e.firstFail) > l.window {
		delete(l.entries, key)
		return true, 0
	}
	return true, 0
}

// fail records a failed attempt and starts a lockout once the threshold is
// reached within the window.
func (l *loginLimiter) fail(key string) (locked bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	e, ok := l.entries[key]
	if !ok || now.Sub(e.firstFail) > l.window {
		e = &limitEntry{firstFail: now}
		l.entries[key] = e
	}
	e.fails++
	if e.fails >= l.maxFails {
		e.lockedUntil = now.Add(l.lockout)
		return true, l.lockout
	}
	return false, 0
}

// reset clears state after a successful login.
func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}
