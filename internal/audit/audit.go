// Package audit provides a cryptographic chained audit logger.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

const genesisHash = "GENESIS"

// ---------------------------------------------------------------------------
// Logger — append-only chained audit log
// ---------------------------------------------------------------------------

// LogEntry is the input to the audit logger.
type LogEntry struct {
	UserID    string
	Username  string
	RootMode  bool
	EventCode models.EventCode
	Params    map[string]string
	Target    string
	Status    string // "success", "failure", "denied"
	IPAddress string
}

// Logger appends tamper-evident entries to the audit chain.
type Logger struct {
	store *db.Store
	mu    sync.Mutex
}

// NewLogger creates a new audit Logger.
func NewLogger(store *db.Store) *Logger {
	return &Logger{store: store}
}

// Log appends a new entry to the audit chain.
func (l *Logger) Log(entry LogEntry) (*models.AuditLog, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Get the previous hash.
	prevHash := genesisHash
	var nextSeq int64 = 1
	if last, err := l.store.GetLastAuditLog(); err == nil {
		prevHash = last.Hash
		nextSeq = last.Seq + 1
	}

	now := time.Now().UTC()

	hash := computeHash(prevHash, nextSeq, now,
		entry.UserID, entry.Username, entry.RootMode,
		entry.EventCode, entry.Params, entry.Target,
		entry.Status, entry.IPAddress)

	record := models.AuditLog{
		ID:        models.GenerateID(),
		Seq:       nextSeq,
		PrevHash:  prevHash,
		Hash:      hash,
		Timestamp: now,
		UserID:    entry.UserID,
		Username:  entry.Username,
		RootMode:  entry.RootMode,
		EventCode: entry.EventCode,
		Params:    entry.Params,
		Target:    entry.Target,
		Status:    entry.Status,
		IPAddress: entry.IPAddress,
	}

	if err := l.store.AppendAuditLog(record); err != nil {
		return nil, err
	}
	return &record, nil
}

// GetAuditLogByID returns a single audit log entry by its ID.
func (l *Logger) GetAuditLogByID(id string) (*models.AuditLog, error) {
	return l.store.GetAuditLogByID(id)
}

// GetLastAuditLog returns the most recent audit log entry.
func (l *Logger) GetLastAuditLog() (*models.AuditLog, error) {
	return l.store.GetLastAuditLog()
}

// computeHash produces SHA256(prevHash|seq|timestamp|userID|username|rootMode|eventCode|sorted_params|target|status|ip).
func computeHash(prevHash string, seq int64, ts time.Time,
	userID, username string, rootMode bool,
	eventCode models.EventCode, params map[string]string,
	target, status, ipAddress string) string {

	var sb strings.Builder
	sb.WriteString(prevHash)
	sb.WriteByte('|')
	fmt.Fprintf(&sb, "%d", seq)
	sb.WriteByte('|')
	fmt.Fprintf(&sb, "%d", ts.Unix())
	sb.WriteByte('|')
	sb.WriteString(userID)
	sb.WriteByte('|')
	sb.WriteString(username)
	sb.WriteByte('|')
	if rootMode {
		sb.WriteString("true")
	} else {
		sb.WriteString("false")
	}
	sb.WriteByte('|')
	sb.WriteString(string(eventCode))
	sb.WriteByte('|')

	// Sort params by key.
	if len(params) > 0 {
		keys := make([]string, 0, len(params))
		for k := range params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(k)
			sb.WriteByte('=')
			sb.WriteString(params[k])
		}
	}
	sb.WriteByte('|')
	sb.WriteString(target)
	sb.WriteByte('|')
	sb.WriteString(status)
	sb.WriteByte('|')
	sb.WriteString(ipAddress)

	h := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(h[:])
}

// ---------------------------------------------------------------------------
// Verifier — chain integrity checker
// ---------------------------------------------------------------------------

// VerificationResult holds the outcome of a chain verification.
type VerificationResult struct {
	Valid           bool   `json:"valid"`
	TotalEntries    int64  `json:"total_entries"`
	VerifiedEntries int64  `json:"verified_entries"`
	FirstBrokenSeq  int64  `json:"first_broken_seq,omitempty"` // 0 if valid
	ErrorMessage    string `json:"error_message,omitempty"`
}

// Verifier checks the integrity of the audit log chain.
type Verifier struct {
	store *db.Store
}

// NewVerifier creates a chain verifier.
func NewVerifier(store *db.Store) *Verifier {
	return &Verifier{store: store}
}

// VerifyChain verifies the entire audit chain from genesis.
func (v *Verifier) VerifyChain() (*VerificationResult, error) {
	entries := v.store.AllAuditLogs()
	return v.verifyEntries(entries), nil
}

// VerifyRange verifies a range of the chain.
func (v *Verifier) VerifyRange(startSeq, endSeq int64) (*VerificationResult, error) {
	all := v.store.AllAuditLogs()
	var filtered []models.AuditLog
	for _, e := range all {
		if e.Seq >= startSeq && e.Seq <= endSeq {
			filtered = append(filtered, e)
		}
	}
	return v.verifyEntries(filtered), nil
}

func (v *Verifier) verifyEntries(entries []models.AuditLog) *VerificationResult {
	result := &VerificationResult{
		TotalEntries: int64(len(entries)),
	}

	if len(entries) == 0 {
		result.Valid = true
		return result
	}

	for i, e := range entries {
		// Verify prev_hash linkage.
		var expectedPrev string
		switch {
		case i > 0:
			expectedPrev = entries[i-1].Hash
		case e.Seq == 1:
			expectedPrev = genesisHash
		default:
			// Range verification starts mid-chain: compare against the real
			// predecessor stored for the previous sequence number. If that
			// predecessor does not exist, this boundary cannot be verified.
			if prev, err := v.store.GetAuditLogBySeq(e.Seq - 1); err == nil {
				expectedPrev = prev.Hash
			}
		}
		if expectedPrev != "" && e.PrevHash != expectedPrev {
			result.FirstBrokenSeq = e.Seq
			result.ErrorMessage = fmt.Sprintf("seq %d: prev_hash mismatch (expected %s, got %s)",
				e.Seq, trunc16(expectedPrev), trunc16(e.PrevHash))
			return result
		}

		// Recompute hash and verify.
		expected := computeHash(e.PrevHash, e.Seq, e.Timestamp,
			e.UserID, e.Username, e.RootMode,
			e.EventCode, e.Params, e.Target,
			e.Status, e.IPAddress)
		if e.Hash != expected {
			result.FirstBrokenSeq = e.Seq
			result.ErrorMessage = fmt.Sprintf("seq %d: hash mismatch (computed %s, stored %s)",
				e.Seq, trunc16(expected), trunc16(e.Hash))
			return result
		}

		result.VerifiedEntries++
	}

	result.Valid = true
	return result
}

// trunc16 shortens a hash for error messages without panicking on short input.
func trunc16(s string) string {
	if len(s) > 16 {
		return s[:16] + "…"
	}
	return s
}

// ---------------------------------------------------------------------------
// QueryService — paginated, filtered audit log queries
// ---------------------------------------------------------------------------

// QueryFilter defines criteria for querying audit logs.
type QueryFilter struct {
	Page         int
	PageSize     int
	UserID       string
	EventCode    string
	RootModeOnly bool
	StartTime    *time.Time
	EndTime      *time.Time
	SearchTarget string
}

// QueryResult is a paginated set of audit log entries.
type QueryResult struct {
	Entries    []models.AuditLog `json:"entries"`
	TotalCount int64             `json:"total_count"`
	Page       int               `json:"page"`
	PageSize   int               `json:"page_size"`
	TotalPages int               `json:"total_pages"`
}

// QueryService provides paginated audit log access.
type QueryService struct {
	store *db.Store
}

// NewQueryService creates a query service.
func NewQueryService(store *db.Store) *QueryService {
	return &QueryService{store: store}
}

// Query executes a filtered, paginated audit log query.
func (qs *QueryService) Query(f QueryFilter) (*QueryResult, error) {
	if f.PageSize <= 0 {
		f.PageSize = 50
	}
	if f.Page <= 0 {
		f.Page = 1
	}

	dbFilter := db.AuditLogFilter{
		UserID:       f.UserID,
		EventCode:    f.EventCode,
		RootModeOnly: f.RootModeOnly,
		StartTime:    f.StartTime,
		EndTime:      f.EndTime,
		SearchTarget: f.SearchTarget,
		Page:         f.Page,
		PageSize:     f.PageSize,
	}

	entries, total, err := qs.store.GetAuditLogs(dbFilter)
	if err != nil {
		return nil, err
	}

	totalPages := int(total) / f.PageSize
	if int(total)%f.PageSize > 0 {
		totalPages++
	}

	return &QueryResult{
		Entries:    entries,
		TotalCount: total,
		Page:       f.Page,
		PageSize:   f.PageSize,
		TotalPages: totalPages,
	}, nil
}
