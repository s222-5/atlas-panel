// Package db provides a JSON file-backed data store for Atlas Panel.
// This implementation will be replaced with SQLite once external
// dependencies become available. It is thread-safe via sync.RWMutex.
package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

// Common errors.
var (
	ErrNotFound      = errors.New("db: record not found")
	ErrAlreadyExists = errors.New("db: record already exists")
)

// ---------------------------------------------------------------------------
// Store — the central data access object
// ---------------------------------------------------------------------------

// Store holds all in-memory collections and persists them as JSON files.
type Store struct {
	dir string
	mu  sync.RWMutex

	users       []models.User
	sessions    []models.Session
	rootSess    []models.RootSession
	auditLogs   []models.AuditLog
	undoEntries []models.UndoEntry
	snippets    []models.Snippet

	auditSeq int64 // monotonic sequence counter
}

// Init creates the data directory and loads existing JSON files.
func Init(dataDir string) (*Store, error) {
	dbDir := filepath.Join(dataDir, "db")
	if err := os.MkdirAll(dbDir, 0700); err != nil {
		return nil, fmt.Errorf("db: create dir: %w", err)
	}

	s := &Store{dir: dbDir}

	// Load each collection from disk (ignore "not found" — means first run).
	_ = s.loadJSON("users.json", &s.users)
	_ = s.loadJSON("sessions.json", &s.sessions)
	_ = s.loadJSON("root_sessions.json", &s.rootSess)
	_ = s.loadJSON("audit_log.json", &s.auditLogs)
	_ = s.loadJSON("undo_entries.json", &s.undoEntries)
	_ = s.loadJSON("snippets.json", &s.snippets)

	// Restore audit sequence counter.
	if len(s.auditLogs) > 0 {
		s.auditSeq = s.auditLogs[len(s.auditLogs)-1].Seq
	}

	return s, nil
}

// ---------------------------------------------------------------------------
// JSON persistence helpers
// ---------------------------------------------------------------------------

func (s *Store) filePath(name string) string {
	return filepath.Join(s.dir, name)
}

func (s *Store) loadJSON(name string, dest interface{}) error {
	data, err := os.ReadFile(s.filePath(name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (s *Store) saveJSON(name string, src interface{}) error {
	data, err := json.MarshalIndent(src, "", "  ")
	if err != nil {
		return fmt.Errorf("db: marshal %s: %w", name, err)
	}
	tmp := s.filePath(name) + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return fmt.Errorf("db: write %s: %w", name, err)
	}
	return os.Rename(tmp, s.filePath(name))
}

// ---------------------------------------------------------------------------
// Users
// ---------------------------------------------------------------------------

func (s *Store) CreateUser(u models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.users {
		if strings.EqualFold(existing.Username, u.Username) {
			return ErrAlreadyExists
		}
	}
	s.users = append(s.users, u)
	return s.saveJSON("users.json", s.users)
}

func (s *Store) GetUserByID(id string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.users {
		if s.users[i].ID == id {
			u := s.users[i]
			return &u, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) GetUserByUsername(username string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.users {
		if strings.EqualFold(s.users[i].Username, username) {
			u := s.users[i]
			return &u, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) UpdateUser(u models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.users {
		if s.users[i].ID == u.ID {
			s.users[i] = u
			return s.saveJSON("users.json", s.users)
		}
	}
	return ErrNotFound
}

func (s *Store) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.users {
		if s.users[i].ID == id {
			s.users = append(s.users[:i], s.users[i+1:]...)
			return s.saveJSON("users.json", s.users)
		}
	}
	return ErrNotFound
}

func (s *Store) ListUsers() ([]models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.User, len(s.users))
	copy(out, s.users)
	return out, nil
}

func (s *Store) UserCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users)
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

func (s *Store) CreateSession(sess models.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = append(s.sessions, sess)
	return s.saveJSON("sessions.json", s.sessions)
}

func (s *Store) GetSession(token string) (*models.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.sessions {
		if s.sessions[i].Token == token {
			sess := s.sessions[i]
			return &sess, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) UpdateSession(sess models.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.sessions {
		if s.sessions[i].ID == sess.ID {
			s.sessions[i] = sess
			return s.saveJSON("sessions.json", s.sessions)
		}
	}
	return ErrNotFound
}

func (s *Store) DeleteSession(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.sessions {
		if s.sessions[i].Token == token {
			s.sessions = append(s.sessions[:i], s.sessions[i+1:]...)
			return s.saveJSON("sessions.json", s.sessions)
		}
	}
	return ErrNotFound
}

func (s *Store) CleanExpiredSessions() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var kept []models.Session
	removed := 0
	for _, sess := range s.sessions {
		if now.After(sess.ExpiresAt) {
			removed++
		} else {
			kept = append(kept, sess)
		}
	}
	if removed > 0 {
		s.sessions = kept
		if err := s.saveJSON("sessions.json", s.sessions); err != nil {
			return 0, err
		}
	}
	return removed, nil
}

// ---------------------------------------------------------------------------
// Root Sessions
// ---------------------------------------------------------------------------

func (s *Store) CreateRootSession(rs models.RootSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rootSess = append(s.rootSess, rs)
	return s.saveJSON("root_sessions.json", s.rootSess)
}

func (s *Store) GetActiveRootSession(userID string) (*models.RootSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now()
	for i := range s.rootSess {
		rs := &s.rootSess[i]
		if rs.UserID == userID && rs.Active && now.Before(rs.ExpiresAt) {
			out := *rs
			return &out, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) EndRootSession(userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rootSess {
		if s.rootSess[i].UserID == userID && s.rootSess[i].Active {
			s.rootSess[i].Active = false
			return s.saveJSON("root_sessions.json", s.rootSess)
		}
	}
	return ErrNotFound
}

func (s *Store) CleanExpiredRootSessions() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	changed := false
	for i := range s.rootSess {
		if s.rootSess[i].Active && now.After(s.rootSess[i].ExpiresAt) {
			s.rootSess[i].Active = false
			changed = true
		}
	}
	if changed {
		return s.saveJSON("root_sessions.json", s.rootSess)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Audit Logs
// ---------------------------------------------------------------------------

func (s *Store) AppendAuditLog(entry models.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auditSeq++
	entry.Seq = s.auditSeq
	s.auditLogs = append(s.auditLogs, entry)
	return s.saveJSON("audit_log.json", s.auditLogs)
}

func (s *Store) GetLastAuditLog() (*models.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.auditLogs) == 0 {
		return nil, ErrNotFound
	}
	entry := s.auditLogs[len(s.auditLogs)-1]
	return &entry, nil
}

func (s *Store) GetAuditLogBySeq(seq int64) (*models.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := sort.Search(len(s.auditLogs), func(i int) bool {
		return s.auditLogs[i].Seq >= seq
	})
	if idx < len(s.auditLogs) && s.auditLogs[idx].Seq == seq {
		entry := s.auditLogs[idx]
		return &entry, nil
	}
	return nil, ErrNotFound
}

// AuditLogFilter defines criteria for querying audit logs.
type AuditLogFilter struct {
	UserID       string
	EventCode    string
	RootModeOnly bool
	StartTime    *time.Time
	EndTime      *time.Time
	SearchTarget string
	Page         int
	PageSize     int
}

func (s *Store) GetAuditLogs(f AuditLogFilter) ([]models.AuditLog, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if f.PageSize <= 0 {
		f.PageSize = 50
	}
	if f.Page <= 0 {
		f.Page = 1
	}

	var filtered []models.AuditLog
	for _, e := range s.auditLogs {
		if f.UserID != "" && e.UserID != f.UserID {
			continue
		}
		if f.EventCode != "" && string(e.EventCode) != f.EventCode {
			continue
		}
		if f.RootModeOnly && !e.RootMode {
			continue
		}
		if f.StartTime != nil && e.Timestamp.Before(*f.StartTime) {
			continue
		}
		if f.EndTime != nil && e.Timestamp.After(*f.EndTime) {
			continue
		}
		if f.SearchTarget != "" && !strings.Contains(strings.ToLower(e.Target), strings.ToLower(f.SearchTarget)) {
			continue
		}
		filtered = append(filtered, e)
	}

	total := int64(len(filtered))

	// Reverse chronological order.
	for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	}

	// Paginate.
	start := (f.Page - 1) * f.PageSize
	if start >= len(filtered) {
		return nil, total, nil
	}
	end := start + f.PageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func (s *Store) CountAuditLogs() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.auditLogs))
}

// AllAuditLogs returns a copy of all audit log entries (for chain verification).
func (s *Store) AllAuditLogs() []models.AuditLog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.AuditLog, len(s.auditLogs))
	copy(out, s.auditLogs)
	return out
}

// ---------------------------------------------------------------------------
// Undo Entries
// ---------------------------------------------------------------------------

func (s *Store) CreateUndoEntry(entry models.UndoEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.undoEntries = append(s.undoEntries, entry)
	return s.saveJSON("undo_entries.json", s.undoEntries)
}

func (s *Store) GetUndoEntry(id string) (*models.UndoEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.undoEntries {
		if s.undoEntries[i].ID == id {
			e := s.undoEntries[i]
			return &e, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) MarkUndone(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.undoEntries {
		if s.undoEntries[i].ID == id {
			s.undoEntries[i].Undone = true
			return s.saveJSON("undo_entries.json", s.undoEntries)
		}
	}
	return ErrNotFound
}

func (s *Store) ListUndoEntries(page, pageSize int) ([]models.UndoEntry, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if pageSize <= 0 {
		pageSize = 50
	}
	if page <= 0 {
		page = 1
	}

	// Reverse chronological.
	all := make([]models.UndoEntry, len(s.undoEntries))
	copy(all, s.undoEntries)
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}

	total := int64(len(all))
	start := (page - 1) * pageSize
	if start >= len(all) {
		return nil, total, nil
	}
	end := start + pageSize
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}

func (s *Store) CleanExpiredUndoEntries() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var kept []models.UndoEntry
	removed := 0
	for _, e := range s.undoEntries {
		if !e.ExpiresAt.IsZero() && now.After(e.ExpiresAt) {
			removed++
		} else {
			kept = append(kept, e)
		}
	}
	if removed > 0 {
		s.undoEntries = kept
		if err := s.saveJSON("undo_entries.json", s.undoEntries); err != nil {
			return 0, err
		}
	}
	return removed, nil
}

// ActiveBlobHashes returns the set of blob hashes still referenced by
// non-expired, non-undone undo entries (used by garbage collection).
func (s *Store) ActiveBlobHashes() map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	refs := make(map[string]bool)
	for _, e := range s.undoEntries {
		if e.BackupBlobHash != "" && !e.Undone {
			refs[e.BackupBlobHash] = true
		}
	}
	return refs
}

// ---------------------------------------------------------------------------
// Snippets
// ---------------------------------------------------------------------------

func (s *Store) CreateSnippet(sn models.Snippet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snippets = append(s.snippets, sn)
	return s.saveJSON("snippets.json", s.snippets)
}

func (s *Store) GetSnippet(id string) (*models.Snippet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.snippets {
		if s.snippets[i].ID == id {
			sn := s.snippets[i]
			return &sn, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) ListSnippetsByUser(userID string) ([]models.Snippet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []models.Snippet
	for _, sn := range s.snippets {
		if sn.UserID == userID {
			out = append(out, sn)
		}
	}
	return out, nil
}

func (s *Store) DeleteSnippet(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.snippets {
		if s.snippets[i].ID == id {
			s.snippets = append(s.snippets[:i], s.snippets[i+1:]...)
			return s.saveJSON("snippets.json", s.snippets)
		}
	}
	return ErrNotFound
}
