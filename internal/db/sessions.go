package db

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

const sessionColumns = `id, user_id, token, ip_address, user_agent,
	created_at, expires_at, last_activity_at`

func scanSession(sc rowScanner) (models.Session, error) {
	var se models.Session
	var created, expires, active string
	err := sc.Scan(&se.ID, &se.UserID, &se.Token, &se.IPAddress,
		&se.UserAgent, &created, &expires, &active)
	if err != nil {
		return se, err
	}
	se.CreatedAt = parseTime(created)
	se.ExpiresAt = parseTime(expires)
	se.LastActivityAt = parseTime(active)
	return se, nil
}

func insertSession(ex execer, se models.Session) error {
	_, err := ex.Exec(`INSERT INTO sessions (`+sessionColumns+`) VALUES (?,?,?,?,?,?,?,?)`,
		se.ID, se.UserID, se.Token, se.IPAddress, se.UserAgent,
		fmtTime(se.CreatedAt), fmtTime(se.ExpiresAt), fmtTime(se.LastActivityAt))
	return err
}

func (s *Store) CreateSession(se models.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := insertSession(s.db, se); err != nil {
		return fmt.Errorf("db: create session: %w", err)
	}
	return nil
}

func (s *Store) GetSession(token string) (*models.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	se, err := scanSession(s.db.QueryRow(`SELECT `+sessionColumns+` FROM sessions WHERE token = ?`, token))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: get session: %w", err)
	}
	return &se, nil
}

func (s *Store) UpdateSession(se models.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`UPDATE sessions SET user_id = ?, token = ?,
		ip_address = ?, user_agent = ?, created_at = ?, expires_at = ?,
		last_activity_at = ? WHERE id = ?`,
		se.UserID, se.Token, se.IPAddress, se.UserAgent,
		fmtTime(se.CreatedAt), fmtTime(se.ExpiresAt),
		fmtTime(se.LastActivityAt), se.ID))
	if err != nil {
		return fmt.Errorf("db: update session: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteSession(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`DELETE FROM sessions WHERE token = ?`, token))
	if err != nil {
		return fmt.Errorf("db: delete session: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// DeleteUserSessions removes every session belonging to userID and returns
// how many were removed (used by the CLI rescue flow).
func (s *Store) DeleteUserSessions(userID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	if err != nil {
		return 0, fmt.Errorf("db: delete user sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("db: delete user sessions: %w", err)
	}
	return int(n), nil
}

func (s *Store) CleanExpiredSessions() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, fmtTime(time.Now()))
	if err != nil {
		return 0, fmt.Errorf("db: clean sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("db: clean sessions: %w", err)
	}
	return int(n), nil
}

// GetUserSessions returns all unexpired sessions for a user, sorted by recent activity.
func (s *Store) GetUserSessions(userID string) ([]models.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT `+sessionColumns+` FROM sessions
		WHERE user_id = ? AND expires_at > ?
		ORDER BY last_activity_at DESC`, userID, fmtTime(time.Now()))
	if err != nil {
		return nil, fmt.Errorf("db: get user sessions: %w", err)
	}
	defer rows.Close()

	var out []models.Session
	for rows.Next() {
		se, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("db: get user sessions: %w", err)
		}
		out = append(out, se)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: get user sessions: %w", err)
	}
	if out == nil {
		out = []models.Session{}
	}
	return out, nil
}

// DeleteSessionByID deletes a single session by its ID and userID.
func (s *Store) DeleteSessionByID(id, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`DELETE FROM sessions WHERE id = ? AND user_id = ?`, id, userID))
	if err != nil {
		return fmt.Errorf("db: delete session by id: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// DeleteOtherUserSessions deletes all sessions for a user except the one with currentToken.
func (s *Store) DeleteOtherUserSessions(userID, currentToken string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`DELETE FROM sessions WHERE user_id = ? AND token != ?`, userID, currentToken)
	if err != nil {
		return 0, fmt.Errorf("db: delete other sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("db: delete other sessions: %w", err)
	}
	return int(n), nil
}

// ---------------------------------------------------------------------------
// Root Sessions
// ---------------------------------------------------------------------------

const rootColumns = `id, user_id, session_id, started_at, expires_at, active`

func scanRoot(sc rowScanner) (models.RootSession, error) {
	var rs models.RootSession
	var started, expires string
	var active int
	err := sc.Scan(&rs.ID, &rs.UserID, &rs.SessionID, &started, &expires, &active)
	if err != nil {
		return rs, err
	}
	rs.StartedAt = parseTime(started)
	rs.ExpiresAt = parseTime(expires)
	rs.Active = active != 0
	return rs, nil
}

func insertRoot(ex execer, rs models.RootSession) error {
	_, err := ex.Exec(`INSERT INTO root_sessions (`+rootColumns+`) VALUES (?,?,?,?,?,?)`,
		rs.ID, rs.UserID, rs.SessionID,
		fmtTime(rs.StartedAt), fmtTime(rs.ExpiresAt), btoi(rs.Active))
	return err
}

func (s *Store) CreateRootSession(rs models.RootSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := insertRoot(s.db, rs); err != nil {
		return fmt.Errorf("db: create root session: %w", err)
	}
	return nil
}

// ReplaceRootSession ends the user's previous grants and records the new one atomically.
func (s *Store) ReplaceRootSession(rs models.RootSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("db: begin root session replacement: %w", err)
	}
	defer tx.Rollback()

	if _, err := endRootSessions(tx, rs.UserID); err != nil {
		return fmt.Errorf("db: end previous root sessions: %w", err)
	}
	if err := insertRoot(tx, rs); err != nil {
		return fmt.Errorf("db: create replacement root session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: commit root session replacement: %w", err)
	}
	return nil
}

func (s *Store) GetActiveRootSession(userID string) (*models.RootSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rs, err := scanRoot(s.db.QueryRow(`SELECT `+rootColumns+`
		FROM root_sessions WHERE user_id = ? AND active = 1 AND expires_at > ?
		ORDER BY rowid LIMIT 1`, userID, fmtTime(time.Now())))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: get root session: %w", err)
	}
	return &rs, nil
}

func (s *Store) EndRootSession(userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := endRootSessions(s.db, userID)
	if err != nil {
		return fmt.Errorf("db: end root session: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func endRootSessions(ex execer, userID string) (bool, error) {
	return affected(ex.Exec(`UPDATE root_sessions SET active = 0 WHERE user_id = ? AND active = 1`, userID))
}

func (s *Store) CleanExpiredRootSessions() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`UPDATE root_sessions SET active = 0
		WHERE active = 1 AND expires_at < ?`, fmtTime(time.Now()))
	if err != nil {
		return fmt.Errorf("db: clean root sessions: %w", err)
	}
	return nil
}
