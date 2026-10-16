package audit

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

func newTestStore(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Init(t.TempDir())
	if err != nil {
		t.Fatalf("db.Init: %v", err)
	}
	return s
}

func mustLog(t *testing.T, l *Logger, e LogEntry) *models.AuditLog {
	t.Helper()
	rec, err := l.Log(e)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	return rec
}

func sampleEntry(i int) LogEntry {
	users := []string{"u1", "u1", "u2", "u2", "u1"}
	events := []models.EventCode{
		models.EventRootModeStart, models.EventServiceStart,
		models.EventServiceStop, models.EventServiceRestart,
		models.EventUserLogin,
	}
	targets := []string{"panel", "nginx.service", "crond.service", "nginx.service", "panel"}
	return LogEntry{
		UserID:    users[i],
		Username:  users[i],
		RootMode:  i%2 == 0,
		EventCode: events[i],
		Params:    map[string]string{"unit": targets[i], "index": string(rune('0' + i))},
		Target:    targets[i],
		Status:    "success",
		IPAddress: "127.0.0.1",
	}
}

// ---------------------------------------------------------------------------
// Logger — chain construction
// ---------------------------------------------------------------------------

func TestLogChainSequenceAndLinkage(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)

	var prev *models.AuditLog
	for i := 0; i < 5; i++ {
		rec := mustLog(t, l, sampleEntry(i))
		if rec.Seq != int64(i+1) {
			t.Fatalf("entry %d Seq = %d, want %d", i, rec.Seq, i+1)
		}
		if i == 0 {
			if rec.PrevHash != genesisHash {
				t.Fatalf("first PrevHash = %q, want %q", rec.PrevHash, genesisHash)
			}
		} else if rec.PrevHash != prev.Hash {
			t.Fatalf("entry %d PrevHash = %q, want %q", i, rec.PrevHash, prev.Hash)
		}
		if rec.Hash == "" {
			t.Fatalf("entry %d has empty hash", i)
		}
		prev = rec
	}

	if store.CountAuditLogs() != 5 {
		t.Fatalf("CountAuditLogs = %d, want 5", store.CountAuditLogs())
	}
}

func TestLogChainConcurrent(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				if _, err := l.Log(sampleEntry(i % 5)); err != nil {
					t.Errorf("Log: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	if store.CountAuditLogs() != 40 {
		t.Fatalf("CountAuditLogs = %d, want 40", store.CountAuditLogs())
	}

	v := NewVerifier(store)
	res, err := v.VerifyChain()
	if err != nil || !res.Valid {
		t.Fatalf("VerifyChain after concurrent logging = %+v, %v", res, err)
	}
	if res.TotalEntries != 40 || res.VerifiedEntries != 40 {
		t.Fatalf("verified %d/%d entries, want 40/40", res.VerifiedEntries, res.TotalEntries)
	}
}

// ---------------------------------------------------------------------------
// Verifier
// ---------------------------------------------------------------------------

func TestVerifyChainValid(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)
	for i := 0; i < 5; i++ {
		mustLog(t, l, sampleEntry(i))
	}

	res, err := NewVerifier(store).VerifyChain()
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !res.Valid || res.TotalEntries != 5 || res.VerifiedEntries != 5 {
		t.Fatalf("VerifyChain = %+v", res)
	}
}

func TestVerifyChainEmpty(t *testing.T) {
	store := newTestStore(t)
	res, err := NewVerifier(store).VerifyChain()
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !res.Valid || res.TotalEntries != 0 {
		t.Fatalf("VerifyChain(empty) = %+v", res)
	}
}

func TestVerifyDetectsHashTamper(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)
	mustLog(t, l, sampleEntry(0))
	mustLog(t, l, sampleEntry(1))
	last, err := store.GetLastAuditLog()
	if err != nil {
		t.Fatalf("GetLastAuditLog: %v", err)
	}

	// Inject an entry with correct linkage but a forged hash.
	if err := store.AppendAuditLog(models.AuditLog{
		ID:        models.GenerateID(),
		PrevHash:  last.Hash,
		Hash:      strings.Repeat("0", 64), // >= 16 chars: verifier slices it
		Timestamp: time.Now().UTC(),
		UserID:    "u1", Username: "u1",
		EventCode: models.EventServiceStart,
		Target:    "nginx.service", Status: "success", IPAddress: "127.0.0.1",
	}); err != nil {
		t.Fatalf("AppendAuditLog: %v", err)
	}

	res, err := NewVerifier(store).VerifyChain()
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if res.Valid {
		t.Fatal("forged hash not detected")
	}
	if res.FirstBrokenSeq != 3 {
		t.Fatalf("FirstBrokenSeq = %d, want 3", res.FirstBrokenSeq)
	}
	if !strings.Contains(res.ErrorMessage, "hash mismatch") {
		t.Fatalf("ErrorMessage = %q, want hash mismatch", res.ErrorMessage)
	}
}

func TestVerifyDetectsBrokenLinkage(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)
	mustLog(t, l, sampleEntry(0))
	mustLog(t, l, sampleEntry(1))

	// Inject an entry whose PrevHash does not match the real chain tip.
	if err := store.AppendAuditLog(models.AuditLog{
		ID:        models.GenerateID(),
		PrevHash:  "FORGED-PREV-HASH-00000000", // >= 16 chars: verifier slices it
		Hash:      strings.Repeat("a", 64),
		Timestamp: time.Now().UTC(),
		UserID:    "u1", Username: "u1",
		EventCode: models.EventServiceStart,
		Target:    "nginx.service", Status: "success", IPAddress: "127.0.0.1",
	}); err != nil {
		t.Fatalf("AppendAuditLog: %v", err)
	}

	res, err := NewVerifier(store).VerifyChain()
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if res.Valid {
		t.Fatal("broken linkage not detected")
	}
	if res.FirstBrokenSeq != 3 {
		t.Fatalf("FirstBrokenSeq = %d, want 3", res.FirstBrokenSeq)
	}
	if !strings.Contains(res.ErrorMessage, "prev_hash mismatch") {
		t.Fatalf("ErrorMessage = %q, want prev_hash mismatch", res.ErrorMessage)
	}
}

func TestVerifyRange(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)
	for i := 0; i < 5; i++ {
		mustLog(t, l, sampleEntry(i))
	}
	v := NewVerifier(store)

	res, err := v.VerifyRange(2, 4)
	if err != nil {
		t.Fatalf("VerifyRange: %v", err)
	}
	if !res.Valid || res.TotalEntries != 3 || res.VerifiedEntries != 3 {
		t.Fatalf("VerifyRange(2,4) = %+v", res)
	}

	res, err = v.VerifyRange(90, 100)
	if err != nil {
		t.Fatalf("VerifyRange: %v", err)
	}
	if !res.Valid || res.TotalEntries != 0 {
		t.Fatalf("VerifyRange(90,100) = %+v", res)
	}
}

// ---------------------------------------------------------------------------
// QueryService
// ---------------------------------------------------------------------------

func TestQueryService(t *testing.T) {
	store := newTestStore(t)
	l := NewLogger(store)
	for i := 0; i < 5; i++ {
		mustLog(t, l, sampleEntry(i))
	}
	qs := NewQueryService(store)

	// Defaults.
	res, err := qs.Query(QueryFilter{})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if res.Page != 1 || res.PageSize != 50 || res.TotalCount != 5 || len(res.Entries) != 5 {
		t.Fatalf("Query(defaults) = page %d size %d total %d len %d",
			res.Page, res.PageSize, res.TotalCount, len(res.Entries))
	}
	if res.TotalPages != 1 {
		t.Fatalf("TotalPages = %d, want 1", res.TotalPages)
	}

	// Filters.
	byUser, err := qs.Query(QueryFilter{UserID: "u1"})
	if err != nil || byUser.TotalCount != 3 {
		t.Fatalf("Query(UserID) = %+v, %v", byUser, err)
	}
	byEvent, err := qs.Query(QueryFilter{EventCode: "SERVICE_START"})
	if err != nil || byEvent.TotalCount != 1 {
		t.Fatalf("Query(EventCode) = %+v, %v", byEvent, err)
	}
	byRoot, err := qs.Query(QueryFilter{RootModeOnly: true})
	if err != nil || byRoot.TotalCount != 3 {
		t.Fatalf("Query(RootModeOnly) = %+v, %v; want 3", byRoot, err)
	}
	byTarget, err := qs.Query(QueryFilter{SearchTarget: "NGINX"})
	if err != nil || byTarget.TotalCount != 2 {
		t.Fatalf("Query(SearchTarget) = %+v, %v; want 2", byTarget, err)
	}

	// Pagination: 5 entries, 2 per page → 3 pages.
	page3, err := qs.Query(QueryFilter{Page: 3, PageSize: 2})
	if err != nil {
		t.Fatalf("Query(page 3): %v", err)
	}
	if page3.TotalCount != 5 || page3.TotalPages != 3 || len(page3.Entries) != 1 {
		t.Fatalf("Query(page 3) = total %d pages %d len %d",
			page3.TotalCount, page3.TotalPages, len(page3.Entries))
	}

	// Page beyond range: empty entries, but total preserved.
	page9, err := qs.Query(QueryFilter{Page: 9, PageSize: 2})
	if err != nil {
		t.Fatalf("Query(page 9): %v", err)
	}
	if page9.TotalCount != 5 || len(page9.Entries) != 0 {
		t.Fatalf("Query(page 9) = total %d len %d", page9.TotalCount, len(page9.Entries))
	}
}
