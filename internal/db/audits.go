package db

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

const auditColumns = `id, seq, prev_hash, hash, timestamp, user_id, username,
	root_mode, event_code, params, target, status, ip_address`

func scanAudit(sc rowScanner) (models.AuditLog, error) {
	var e models.AuditLog
	var ts, params string
	var rootMode int
	err := sc.Scan(&e.ID, &e.Seq, &e.PrevHash, &e.Hash, &ts,
		&e.UserID, &e.Username, &rootMode, &e.EventCode, &params,
		&e.Target, &e.Status, &e.IPAddress)
	if err != nil {
		return e, err
	}
	e.Timestamp = parseTime(ts)
	e.RootMode = rootMode != 0
	e.Params = decodeMap(params)
	return e, nil
}

func insertAudit(ex execer, e models.AuditLog) error {
	_, err := ex.Exec(`INSERT INTO audit_logs (`+auditColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.Seq, e.PrevHash, e.Hash, fmtTime(e.Timestamp),
		e.UserID, e.Username, btoi(e.RootMode), string(e.EventCode),
		jsonMap(e.Params), e.Target, e.Status, e.IPAddress)
	return err
}

func (s *Store) AppendAuditLog(entry models.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var cur sql.NullInt64
	if err := s.db.QueryRow(`SELECT MAX(seq) FROM audit_logs`).Scan(&cur); err != nil {
		return fmt.Errorf("db: audit seq: %w", err)
	}
	entry.Seq = cur.Int64 + 1
	if err := insertAudit(s.db, entry); err != nil {
		return fmt.Errorf("db: append audit: %w", err)
	}
	return nil
}

func (s *Store) GetLastAuditLog() (*models.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, err := scanAudit(s.db.QueryRow(`SELECT ` + auditColumns + `
		FROM audit_logs ORDER BY seq DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: last audit: %w", err)
	}
	return &e, nil
}

func (s *Store) GetAuditLogBySeq(seq int64) (*models.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, err := scanAudit(s.db.QueryRow(`SELECT `+auditColumns+` FROM audit_logs WHERE seq = ?`, seq))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: audit by seq: %w", err)
	}
	return &e, nil
}

// GetAuditLogByID looks up a single audit entry by its ID.
func (s *Store) GetAuditLogByID(id string) (*models.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, err := scanAudit(s.db.QueryRow(`SELECT `+auditColumns+` FROM audit_logs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db: audit by id: %w", err)
	}
	return &e, nil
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

	var conds []string
	var args []any
	if f.UserID != "" {
		conds = append(conds, "user_id = ?")
		args = append(args, f.UserID)
	}
	if f.EventCode != "" {
		conds = append(conds, "event_code = ?")
		args = append(args, f.EventCode)
	}
	if f.RootModeOnly {
		conds = append(conds, "root_mode = 1")
	}
	if f.StartTime != nil {
		conds = append(conds, "timestamp >= ?")
		args = append(args, fmtTime(*f.StartTime))
	}
	if f.EndTime != nil {
		conds = append(conds, "timestamp <= ?")
		args = append(args, fmtTime(*f.EndTime))
	}
	if f.SearchTarget != "" {
		// Literal case-insensitive substring (mirrors the old
		// strings.Contains fold; instr avoids LIKE wildcard semantics).
		conds = append(conds, "instr(lower(target), lower(?)) > 0")
		args = append(args, f.SearchTarget)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM audit_logs`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("db: audit count: %w", err)
	}

	offset := (f.Page - 1) * f.PageSize
	rows, err := s.db.Query(`SELECT `+auditColumns+`
		FROM audit_logs`+where+` ORDER BY seq DESC LIMIT ? OFFSET ?`,
		append(args, f.PageSize, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("db: audit query: %w", err)
	}
	defer rows.Close()

	var out []models.AuditLog
	for rows.Next() {
		e, err := scanAudit(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("db: audit query: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("db: audit query: %w", err)
	}
	return out, total, nil
}

func (s *Store) CountAuditLogs() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var n int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM audit_logs`).Scan(&n); err != nil {
		return 0
	}
	return n
}

// AllAuditLogs returns a copy of all audit log entries (for chain verification).
func (s *Store) AllAuditLogs() []models.AuditLog {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT ` + auditColumns + ` FROM audit_logs ORDER BY seq ASC`)
	if err != nil {
		return []models.AuditLog{}
	}
	defer rows.Close()

	out := make([]models.AuditLog, 0)
	for rows.Next() {
		e, err := scanAudit(rows)
		if err != nil {
			return []models.AuditLog{}
		}
		out = append(out, e)
	}
	return out
}
