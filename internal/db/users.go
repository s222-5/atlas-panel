package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/atlas-panel/atlas/internal/models"
)

const userColumns = `id, username, password_hash, salt, totp_secret,
	totp_enabled, recovery_codes, role, linux_user, created_at, updated_at`

func scanUser(sc rowScanner) (models.User, error) {
	var u models.User
	var codes, created, updated string
	var totpEnabled int
	err := sc.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Salt,
		&u.TOTPSecret, &totpEnabled, &codes, &u.Role, &u.LinuxUser,
		&created, &updated)
	if err != nil {
		return u, err
	}
	u.TOTPEnabled = totpEnabled != 0
	u.RecoveryCodes = decodeSlice(codes)
	u.CreatedAt = parseTime(created)
	u.UpdatedAt = parseTime(updated)
	return u, nil
}

func insertUser(ex execer, u models.User) error {
	_, err := ex.Exec(`INSERT INTO users (`+userColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Username, u.PasswordHash, u.Salt, u.TOTPSecret,
		btoi(u.TOTPEnabled), jsonSlice(u.RecoveryCodes), string(u.Role),
		u.LinuxUser, fmtTime(u.CreatedAt), fmtTime(u.UpdatedAt))
	return err
}

func (s *Store) CreateUser(u models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var one int
	err := s.db.QueryRow(`SELECT 1 FROM users WHERE username = ? COLLATE NOCASE`, u.Username).Scan(&one)
	if err == nil {
		return ErrAlreadyExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("db: create user: %w", err)
	}
	if err := insertUser(s.db, u); err != nil {
		return fmt.Errorf("db: create user: %w", err)
	}
	return nil
}

func (s *Store) GetUserByID(id string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, err := scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: get user: %w", err)
	}
	return &u, nil
}

func (s *Store) GetUserByUsername(username string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, err := scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE username = ? COLLATE NOCASE`, username))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: get user: %w", err)
	}
	return &u, nil
}

func (s *Store) UpdateUser(u models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`UPDATE users SET username = ?, password_hash = ?,
		salt = ?, totp_secret = ?, totp_enabled = ?, recovery_codes = ?,
		role = ?, linux_user = ?, created_at = ?, updated_at = ?
		WHERE id = ?`,
		u.Username, u.PasswordHash, u.Salt, u.TOTPSecret,
		btoi(u.TOTPEnabled), jsonSlice(u.RecoveryCodes), string(u.Role),
		u.LinuxUser, fmtTime(u.CreatedAt), fmtTime(u.UpdatedAt), u.ID))
	if err != nil {
		return fmt.Errorf("db: update user: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`DELETE FROM users WHERE id = ?`, id))
	if err != nil {
		return fmt.Errorf("db: delete user: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListUsers() ([]models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT ` + userColumns + ` FROM users ORDER BY rowid`)
	if err != nil {
		return nil, fmt.Errorf("db: list users: %w", err)
	}
	defer rows.Close()

	var out []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("db: list users: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list users: %w", err)
	}
	if out == nil {
		out = []models.User{}
	}
	return out, nil
}

func (s *Store) UserCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0
	}
	return n
}
