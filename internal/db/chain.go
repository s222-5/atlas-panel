package db

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

// genesisPrevHash is the prev_hash of the first audit entry, mirrored from
// internal/audit (which db cannot import — audit depends on db).
const genesisPrevHash = "GENESIS"

// verifyAuditChain recomputes the audit chain over the migrated rows before
// commit (recipe step 5): dense increasing seq, unbroken prev_hash linkage
// from GENESIS, and byte-exact hash recomputation. Any mismatch rolls back
// the migration.
func verifyAuditChain(entries []models.AuditLog) error {
	prev := genesisPrevHash
	var lastSeq int64
	for i, e := range entries {
		if e.Seq <= lastSeq {
			return fmt.Errorf("audit chain: seq %d at row %d (want > %d)",
				e.Seq, i, lastSeq)
		}
		if e.PrevHash != prev {
			return fmt.Errorf("audit chain: prev hash mismatch at seq %d", e.Seq)
		}
		if want := computeAuditHash(e.PrevHash, e.Seq, e.Timestamp,
			e.UserID, e.Username, e.RootMode, e.EventCode, e.Params,
			e.Target, e.Status, e.IPAddress); e.Hash != want {
			return fmt.Errorf("audit chain: hash mismatch at seq %d", e.Seq)
		}
		prev = e.Hash
		lastSeq = e.Seq
	}
	return nil
}

// computeAuditHash mirrors internal/audit.computeHash: SHA256 over
// prevHash|seq|unix-seconds|userID|username|rootMode|eventCode|sorted
// params|target|status|ip. A duplicate here is deliberate — importing the
// audit package would create an import cycle (audit depends on db).
func computeAuditHash(prevHash string, seq int64, ts time.Time,
	userID, username string, rootMode bool,
	eventCode models.EventCode, params map[string]string,
	target, status, ipAddress string,
) string {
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
