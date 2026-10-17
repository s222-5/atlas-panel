package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/atlas-panel/atlas/internal/models"
)

const snippetColumns = `id, user_id, title, command, created_at`

func scanSnippet(sc rowScanner) (models.Snippet, error) {
	var sn models.Snippet
	var created string
	err := sc.Scan(&sn.ID, &sn.UserID, &sn.Title, &sn.Command, &created)
	if err != nil {
		return sn, err
	}
	sn.CreatedAt = parseTime(created)
	return sn, nil
}

func insertSnippet(ex execer, sn models.Snippet) error {
	_, err := ex.Exec(`INSERT INTO snippets (`+snippetColumns+`) VALUES (?,?,?,?,?)`,
		sn.ID, sn.UserID, sn.Title, sn.Command, fmtTime(sn.CreatedAt))
	return err
}

func (s *Store) CreateSnippet(sn models.Snippet) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := insertSnippet(s.db, sn); err != nil {
		return fmt.Errorf("db: create snippet: %w", err)
	}
	return nil
}

func (s *Store) GetSnippet(id string) (*models.Snippet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sn, err := scanSnippet(s.db.QueryRow(`SELECT `+snippetColumns+` FROM snippets WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: get snippet: %w", err)
	}
	return &sn, nil
}

func (s *Store) ListSnippetsByUser(userID string) ([]models.Snippet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT `+snippetColumns+`
		FROM snippets WHERE user_id = ? ORDER BY rowid`, userID)
	if err != nil {
		return nil, fmt.Errorf("db: list snippets: %w", err)
	}
	defer rows.Close()

	var out []models.Snippet
	for rows.Next() {
		sn, err := scanSnippet(rows)
		if err != nil {
			return nil, fmt.Errorf("db: list snippets: %w", err)
		}
		out = append(out, sn)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list snippets: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteSnippet(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ok, err := affected(s.db.Exec(`DELETE FROM snippets WHERE id = ?`, id))
	if err != nil {
		return fmt.Errorf("db: delete snippet: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}
