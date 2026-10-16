// Package rootmode manages time-bound privilege escalation (sudo-like root mode).
package rootmode

import (
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// Manager handles root-mode activation, checking, and deactivation.
type Manager struct {
	store           *db.Store
	defaultDuration time.Duration
}

// NewManager creates a root-mode manager.
func NewManager(store *db.Store, defaultDuration time.Duration) *Manager {
	return &Manager{
		store:           store,
		defaultDuration: defaultDuration,
	}
}

// Activate starts a time-bound root mode session. If duration is 0, the
// configured default duration is used.
func (m *Manager) Activate(userID, sessionID string, duration time.Duration) (*models.RootSession, error) {
	// Deactivate any existing session first.
	_ = m.store.EndRootSession(userID)

	if duration <= 0 {
		duration = m.defaultDuration
	}

	now := time.Now()
	rs := models.RootSession{
		ID:        models.GenerateID(),
		UserID:    userID,
		SessionID: sessionID,
		StartedAt: now,
		ExpiresAt: now.Add(duration),
		Active:    true,
	}
	if err := m.store.CreateRootSession(rs); err != nil {
		return nil, err
	}
	return &rs, nil
}

// IsActive checks whether the user has an active, non-expired root session.
func (m *Manager) IsActive(userID string) (*models.RootSession, bool) {
	rs, err := m.store.GetActiveRootSession(userID)
	if err != nil {
		return nil, false
	}
	if time.Now().After(rs.ExpiresAt) {
		_ = m.store.EndRootSession(userID)
		return nil, false
	}
	return rs, true
}

// Deactivate terminates root mode early.
func (m *Manager) Deactivate(userID string) error {
	return m.store.EndRootSession(userID)
}

// GetRemainingTime returns how much time is left in the root session.
// Returns 0 if no active session exists.
func (m *Manager) GetRemainingTime(userID string) time.Duration {
	rs, ok := m.IsActive(userID)
	if !ok {
		return 0
	}
	remaining := time.Until(rs.ExpiresAt)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// CleanupExpired deactivates all expired root sessions.
func (m *Manager) CleanupExpired() error {
	return m.store.CleanExpiredRootSessions()
}
