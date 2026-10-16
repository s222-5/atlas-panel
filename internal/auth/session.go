package auth

import (
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// SessionManager handles creation, validation, and cleanup of browser sessions.
type SessionManager struct {
	store             *db.Store
	sessionLifetime   time.Duration
	inactivityTimeout time.Duration
}

// NewSessionManager creates a SessionManager with the given lifetimes.
func NewSessionManager(store *db.Store, lifetime, timeout time.Duration) *SessionManager {
	return &SessionManager{
		store:             store,
		sessionLifetime:   lifetime,
		inactivityTimeout: timeout,
	}
}

// CreateSession generates a new authenticated session.
func (sm *SessionManager) CreateSession(userID, ipAddress, userAgent string) (*models.Session, error) {
	now := time.Now()
	sess := models.Session{
		ID:             models.GenerateID(),
		UserID:         userID,
		Token:          GenerateToken(32), // 64-char hex
		IPAddress:      ipAddress,
		UserAgent:      userAgent,
		CreatedAt:      now,
		ExpiresAt:      now.Add(sm.sessionLifetime),
		LastActivityAt: now,
	}
	if err := sm.store.CreateSession(sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

// ValidateSession checks that a session token is valid, not expired,
// and not idle beyond the inactivity timeout. On success it bumps
// LastActivityAt.
func (sm *SessionManager) ValidateSession(token string) (*models.Session, error) {
	sess, err := sm.store.GetSession(token)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if now.After(sess.ExpiresAt) {
		_ = sm.store.DeleteSession(token)
		return nil, db.ErrNotFound
	}
	if now.Sub(sess.LastActivityAt) > sm.inactivityTimeout {
		_ = sm.store.DeleteSession(token)
		return nil, db.ErrNotFound
	}
	sess.LastActivityAt = now
	_ = sm.store.UpdateSession(*sess)
	return sess, nil
}

// DestroySession removes a session by token.
func (sm *SessionManager) DestroySession(token string) error {
	return sm.store.DeleteSession(token)
}

// CleanupExpiredSessions removes all expired sessions and returns the count.
func (sm *SessionManager) CleanupExpiredSessions() (int, error) {
	return sm.store.CleanExpiredSessions()
}

// GenerateCSRFToken creates a random CSRF token.
func (sm *SessionManager) GenerateCSRFToken() string {
	return GenerateToken(32)
}
