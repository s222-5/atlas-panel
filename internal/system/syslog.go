// Package system provides system-level event reading (auditd, logins, sudo)
// through the root helper process. All external commands are executed without
// a shell (exec.Command with argument arrays) and all parameters are strictly
// validated before being passed to the OS (design doc §3: privilege separation
// and command injection prevention).
package system

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/ipc"
)

// ErrAuditdUnavailable is returned when auditd is not installed or not running.
var ErrAuditdUnavailable = errors.New("auditd is not installed or not running")

// Validation patterns.
var (
	usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`)
	uidRe      = regexp.MustCompile(`^\d{1,10}$`)
	rfc3339Re  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})?$`)
	keywordRe  = regexp.MustCompile(`^[ -~]{1,200}$`)
	// ausearch SYSCALL line field extraction.
	syscallRe = regexp.MustCompile(`type=SYSCALL\s+msg=audit\(([^:]+):(\d+)\):\s*(.*)$`)
	fieldRe   = regexp.MustCompile(`(\w+)="([^"]*)"|(\w+)=(\S+)`)
)

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------

func validateLimit(n int) (int, error) {
	if n <= 0 {
		n = 50
	}
	if n > 200 {
		return 0, errors.New("limit must be between 1 and 200")
	}
	return n, nil
}

func validateOffset(n int) (int, error) {
	if n < 0 {
		return 0, errors.New("offset must be >= 0")
	}
	return n, nil
}

func validateUser(s string) error {
	if s == "" {
		return nil
	}
	if !usernameRe.MatchString(s) && !uidRe.MatchString(s) {
		return errors.New("invalid user filter")
	}
	return nil
}

func validateTime(s string) error {
	if s == "" {
		return nil
	}
	if !rfc3339Re.MatchString(s) {
		return errors.New("invalid time format (want RFC3339)")
	}
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		return errors.New("invalid time value")
	}
	return nil
}

func validateKeyword(s string) error {
	if s == "" {
		return nil
	}
	if !keywordRe.MatchString(s) {
		return errors.New("invalid keyword")
	}
	return nil
}

// ---------------------------------------------------------------------------
// audit.search — parse ausearch output
// ---------------------------------------------------------------------------

// parseAuditSearchOutput parses raw ausearch text output into structured
// entries. It is a pure function (no exec) so it can be tested without
// auditd being installed.
func parseAuditSearchOutput(text string) ([]ipc.AuditSearchEntry, error) {
	var entries []ipc.AuditSearchEntry
	scanner := bufio.NewScanner(strings.NewReader(text))
	// Collect SYSCALL lines and their corresponding EXECVE lines by msg id.
	type pending struct {
		entry ipc.AuditSearchEntry
		msgID string
	}
	var pendings []pending

	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "type=SYSCALL") {
			entry, msgID, ok := parseAuditSYSCALL(line)
			if ok {
				pendings = append(pendings, pending{entry: entry, msgID: msgID})
			}
		} else if strings.Contains(line, "type=EXECVE") {
			msgID, args := parseAuditEXECVE(line)
			for i := range pendings {
				if pendings[i].msgID == msgID && pendings[i].entry.Args == "" {
					pendings[i].entry.Args = args
					break
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	for _, p := range pendings {
		entries = append(entries, p.entry)
	}
	return entries, nil
}

func parseAuditSYSCALL(line string) (ipc.AuditSearchEntry, string, bool) {
	m := syscallRe.FindStringSubmatch(line)
	if m == nil {
		return ipc.AuditSearchEntry{}, "", false
	}
	ts := m[1]
	msgID := m[2]
	rest := m[3]

	entry := ipc.AuditSearchEntry{}
	if sec, err := strconv.ParseFloat(ts, 64); err == nil {
		entry.Time = time.Unix(int64(sec), 0).UTC().Format(time.RFC3339)
	} else {
		entry.Time = ts
	}

	for _, fm := range fieldRe.FindAllStringSubmatch(rest, -1) {
		key, val := "", ""
		if fm[1] != "" {
			key, val = fm[1], fm[2]
		} else {
			key, val = fm[3], fm[4]
		}
		switch key {
		case "auid":
			entry.AUID = val
		case "uid":
			entry.UID = val
		case "euid":
			entry.EUID = val
		case "exe":
			entry.Exe = val
		case "comm":
			if entry.Exe == "" {
				entry.Exe = val
			}
		case "success":
			entry.Success = val == "yes"
		case "tty":
			entry.TTY = val
		case "addr":
			entry.Src = val
		}
	}

	entry.Privileged = entry.EUID == "0" || (entry.EUID == "" && entry.UID == "0")
	return entry, msgID, true
}

func parseAuditEXECVE(line string) (string, string) {
	// Extract msg id from msg=audit(ts:seq)
	msgRe := regexp.MustCompile(`msg=audit\([^:]+:(\d+)\)`)
	msgM := msgRe.FindStringSubmatch(line)
	msgID := ""
	if len(msgM) > 1 {
		msgID = msgM[1]
	}

	// Extract argc and aN="value" pairs
	args := []string{}
	argRe := regexp.MustCompile(`a\d+="([^"]*)"`)
	for _, am := range argRe.FindAllStringSubmatch(line, -1) {
		if len(am) > 1 {
			args = append(args, am[1])
		}
	}
	return msgID, strings.Join(args, " ")
}

// searchAuditd runs ausearch (or equivalent) with validated arguments and
// returns parsed entries. If ausearch is not available it returns
// ErrAuditdUnavailable.
func searchAuditd(ctx context.Context, req ipc.AuditSearchRequest) ([]ipc.AuditSearchEntry, int, error) {
	if _, err := validateLimit(req.Limit); err != nil {
		return nil, 0, err
	}
	if _, err := validateOffset(req.Offset); err != nil {
		return nil, 0, err
	}
	if err := validateUser(req.User); err != nil {
		return nil, 0, err
	}
	if err := validateUser(req.AUID); err != nil {
		return nil, 0, err
	}
	if err := validateUser(req.UID); err != nil {
		return nil, 0, err
	}
	if err := validateTime(req.Start); err != nil {
		return nil, 0, err
	}
	if err := validateTime(req.End); err != nil {
		return nil, 0, err
	}
	if err := validateKeyword(req.Keyword); err != nil {
		return nil, 0, err
	}

	args := []string{}
	// ausearch flags: -ts (start), -te (end), -ui (uid), -ua (auid),
	// -c (comm match), -i (interpret), --limit
	if req.Start != "" {
		args = append(args, "-ts", req.Start)
	}
	if req.End != "" {
		args = append(args, "-te", req.End)
	}
	if req.UID != "" {
		args = append(args, "-ui", req.UID)
	}
	if req.AUID != "" {
		args = append(args, "-ua", req.AUID)
	}
	if req.Keyword != "" {
		args = append(args, "-c", req.Keyword)
	}
	if req.Limit > 0 {
		args = append(args, "--limit", strconv.Itoa(req.Limit))
	}
	args = append(args, "-i")

	cmd := exec.CommandContext(ctx, "ausearch", args...)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, 0, ErrAuditdUnavailable
		}
		// ausearch may exit non-zero when no records match; that's not an error.
		if exErr, ok := err.(*exec.ExitError); ok && exErr.ExitCode() != 0 {
			// Still try to parse partial output if any.
			if len(out) == 0 {
				return []ipc.AuditSearchEntry{}, 0, nil
			}
		} else {
			return nil, 0, fmt.Errorf("ausearch: %w", err)
		}
	}

	entries, err := parseAuditSearchOutput(string(out))
	if err != nil {
		return nil, 0, fmt.Errorf("parse audit output: %w", err)
	}

	// Apply client-side offset and limit for pagination.
	total := len(entries)
	if req.Offset > 0 && req.Offset < total {
		entries = entries[req.Offset:]
	}
	if req.Limit > 0 && req.Limit < len(entries) {
		entries = entries[:req.Limit]
	}
	return entries, total, nil
}

// ---------------------------------------------------------------------------
// logins.list — parse last / lastb output
// ---------------------------------------------------------------------------

// parseLoginsOutput parses raw last/lastb text output into structured entries.
func parseLoginsOutput(text string, failed bool) ([]ipc.LoginEntry, error) {
	var entries []ipc.LoginEntry
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "wtmp") || strings.HasPrefix(line, "btmp") {
			continue
		}
		entry, ok := parseLoginLine(line, failed)
		if ok {
			entries = append(entries, entry)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

// last line format:
// user    tty      host         start_time - end_time  (duration)
// reboot  system boot  kernel     start_time - end_time  (duration)
// wtmp begins ...
func parseLoginLine(line string, failed bool) (ipc.LoginEntry, bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return ipc.LoginEntry{}, false
	}

	user := fields[0]
	// Skip pseudo-users.
	if user == "reboot" || user == "runlevel" || user == "shutdown" {
		entry := ipc.LoginEntry{
			User:    user,
			Type:    "reboot",
			Success: true,
		}
		// Try to parse time after "system boot"
		if len(fields) > 3 {
			entry.Time = parseLastTime(fields[3:])
		}
		return entry, true
	}

	entry := ipc.LoginEntry{
		User:    user,
		Success: !failed,
		Type:    "login",
	}

	idx := 1
	if len(fields) > idx && fields[idx] != ":" {
		entry.TTY = fields[idx]
		idx++
	}
	if len(fields) > idx && fields[idx] != ":" {
		entry.Host = fields[idx]
		idx++
	}
	if len(fields) > idx {
		entry.Time = parseLastTime(fields[idx:])
	}

	if failed {
		entry.Type = "failed"
		entry.Success = false
	}

	return entry, true
}

var monthMap = map[string]int{
	"Jan": 1, "Feb": 2, "Mar": 3, "Apr": 4, "May": 5, "Jun": 6,
	"Jul": 7, "Aug": 8, "Sep": 9, "Oct": 10, "Nov": 11, "Dec": 12,
}

func parseLastTime(fields []string) string {
	// last format: "Mon Oct  1 10:00:00 2024" or "Oct  1 10:00:00 2024"
	// Fields after user/tty/host: ["Oct", "1", "10:00:00", "2024"] or with weekday
	start := 0
	if len(fields) > 0 {
		if _, ok := monthMap[fields[0]]; ok {
			start = 0
		} else {
			start = 1 // skip weekday
		}
	}
	if start+3 >= len(fields) {
		return ""
	}
	month := monthMap[fields[start]]
	day, _ := strconv.Atoi(strings.TrimSpace(fields[start+1]))
	timeStr := fields[start+2]
	year, _ := strconv.Atoi(fields[start+3])
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	// Parse HH:MM:SS
	if parts := strings.Split(timeStr, ":"); len(parts) == 3 {
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		t = t.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	return t.Format(time.RFC3339)
}

func listLogins(ctx context.Context, req ipc.LoginsListRequest, failed bool) ([]ipc.LoginEntry, int, error) {
	if _, err := validateLimit(req.Limit); err != nil {
		return nil, 0, err
	}
	if _, err := validateOffset(req.Offset); err != nil {
		return nil, 0, err
	}
	if err := validateUser(req.User); err != nil {
		return nil, 0, err
	}
	if err := validateTime(req.Start); err != nil {
		return nil, 0, err
	}
	if err := validateTime(req.End); err != nil {
		return nil, 0, err
	}

	cmdName := "last"
	if failed {
		cmdName = "lastb"
	}

	args := []string{}
	if req.User != "" {
		args = append(args, req.User)
	}
	// -F for full timestamps, -n for number of lines
	if req.Limit > 0 {
		args = append(args, "-n", strconv.Itoa(req.Limit))
	}
	args = append(args, "-F")

	cmd := exec.CommandContext(ctx, cmdName, args...)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, 0, fmt.Errorf("%s: %w", cmdName, ErrAuditdUnavailable)
		}
		if exErr, ok := err.(*exec.ExitError); ok && exErr.ExitCode() != 0 {
			if len(out) == 0 {
				return []ipc.LoginEntry{}, 0, nil
			}
		} else {
			return nil, 0, fmt.Errorf("%s: %w", cmdName, err)
		}
	}

	entries, err := parseLoginsOutput(string(out), failed)
	if err != nil {
		return nil, 0, fmt.Errorf("parse %s output: %w", cmdName, err)
	}

	// Filter by user if specified.
	if req.User != "" {
		filtered := entries[:0]
		for _, e := range entries {
			if e.User == req.User {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}

	// Filter by time range.
	if req.Start != "" || req.End != "" {
		filtered := entries[:0]
		for _, e := range entries {
			t, err := time.Parse(time.RFC3339, e.Time)
			if err != nil {
				continue
			}
			if req.Start != "" {
				start, _ := time.Parse(time.RFC3339, req.Start)
				if !start.IsZero() && t.Before(start) {
					continue
				}
			}
			if req.End != "" {
				end, _ := time.Parse(time.RFC3339, req.End)
				if !end.IsZero() && t.After(end) {
					continue
				}
			}
			filtered = append(filtered, e)
		}
		entries = filtered
	}

	total := len(entries)
	if req.Offset > 0 && req.Offset < total {
		entries = entries[req.Offset:]
	}
	if req.Limit > 0 && req.Limit < len(entries) {
		entries = entries[:req.Limit]
	}
	return entries, total, nil
}

// ---------------------------------------------------------------------------
// sudo.list — parse auth.log / secure output
// ---------------------------------------------------------------------------

// parseSudoOutput parses raw sudo log text output into structured entries.
// Expected lines come from /var/log/auth.log or /var/log/secure:
// "Oct  1 10:00:01 host sudo: user : TTY=pts/0 ; PWD=/home/user ; COMMAND=/usr/bin/apt update"
func parseSudoOutput(text string) ([]ipc.SudoEntry, error) {
	var entries []ipc.SudoEntry
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.Contains(line, "sudo:") {
			continue
		}
		entry, ok := parseSudoLine(line)
		if ok {
			entries = append(entries, entry)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func parseSudoLine(line string) (ipc.SudoEntry, bool) {
	userRe := regexp.MustCompile(`sudo:\s+(\S+)\s*:`)
	userM := userRe.FindStringSubmatch(line)
	if userM == nil {
		return ipc.SudoEntry{}, false
	}
	user := userM[1]
	entry := ipc.SudoEntry{User: user, Success: true}

	if ttyRe := regexp.MustCompile(`TTY=(\S+)`); ttyRe.MatchString(line) {
		entry.TTY = ttyRe.FindStringSubmatch(line)[1]
	}
	if pwdRe := regexp.MustCompile(`PWD=(\S+)`); pwdRe.MatchString(line) {
		entry.CWD = pwdRe.FindStringSubmatch(line)[1]
	}
	if cmdRe := regexp.MustCompile(`COMMAND=(.+)$`); cmdRe.MatchString(line) {
		entry.Command = strings.TrimSpace(cmdRe.FindStringSubmatch(line)[1])
	}

	tsRe := regexp.MustCompile(`^(\w{3}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2})`)
	if tsM := tsRe.FindStringSubmatch(line); tsM != nil {
		entry.Time = parseSyslogTime(tsM[1])
	}
	return entry, true
}

func parseSyslogTime(s string) string {
	parts := strings.Fields(s)
	if len(parts) < 3 {
		return ""
	}
	month := monthMap[parts[0]]
	day, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
	timeStr := parts[2]
	year := time.Now().Year()
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if hms := strings.Split(timeStr, ":"); len(hms) == 3 {
		h, _ := strconv.Atoi(hms[0])
		m, _ := strconv.Atoi(hms[1])
		sec, _ := strconv.Atoi(hms[2])
		t = t.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second)
	}
	return t.Format(time.RFC3339)
}

func listSudo(ctx context.Context, req ipc.SudoListRequest) ([]ipc.SudoEntry, int, error) {
	if _, err := validateLimit(req.Limit); err != nil {
		return nil, 0, err
	}
	if _, err := validateOffset(req.Offset); err != nil {
		return nil, 0, err
	}
	if err := validateUser(req.User); err != nil {
		return nil, 0, err
	}
	if err := validateTime(req.Start); err != nil {
		return nil, 0, err
	}
	if err := validateTime(req.End); err != nil {
		return nil, 0, err
	}

	logFiles := []string{"/var/log/auth.log", "/var/log/secure"}
	var out []byte
	var err error

	for _, f := range logFiles {
		data, rdErr := os.ReadFile(f)
		if rdErr == nil {
			out = data
			break
		}
		err = rdErr
	}

	if out == nil {
		cmd := exec.CommandContext(ctx, "journalctl", "-u", "sudo", "--no-pager",
			"-n", strconv.Itoa(req.Limit), "-o", "short")
		out, err = cmd.Output()
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return nil, 0, ErrAuditdUnavailable
			}
			return nil, 0, fmt.Errorf("sudo log: %w", err)
		}
	}

	entries, err := parseSudoOutput(string(out))
	if err != nil {
		return nil, 0, fmt.Errorf("parse sudo output: %w", err)
	}

	if req.User != "" {
		filtered := entries[:0]
		for _, e := range entries {
			if e.User == req.User {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}

	if req.Start != "" || req.End != "" {
		filtered := entries[:0]
		for _, e := range entries {
			t, err := time.Parse(time.RFC3339, e.Time)
			if err != nil {
				continue
			}
			if req.Start != "" {
				start, _ := time.Parse(time.RFC3339, req.Start)
				if !start.IsZero() && t.Before(start) {
					continue
				}
			}
			if req.End != "" {
				end, _ := time.Parse(time.RFC3339, req.End)
				if !end.IsZero() && t.After(end) {
					continue
				}
			}
			filtered = append(filtered, e)
		}
		entries = filtered
	}

	total := len(entries)
	if req.Offset > 0 && req.Offset < total {
		entries = entries[req.Offset:]
	}
	if req.Limit > 0 && req.Limit < len(entries) {
		entries = entries[:req.Limit]
	}
	return entries, total, nil
}

// ---------------------------------------------------------------------------
// IPC handler registration
// ---------------------------------------------------------------------------

// RegisterHandlers registers all system event handlers on the IPC server.
func RegisterHandlers(srv *ipc.Server) {
	srv.Register(ipc.TypeAuditSearch, handleAuditSearch)
	srv.Register(ipc.TypeLoginsList, handleLoginsList)
	srv.Register(ipc.TypeSudoList, handleSudoList)
}

func handleAuditSearch(ctx context.Context, req *ipc.Request) (any, error) {
	var p ipc.AuditSearchRequest
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return nil, err
	}
	entries, total, err := searchAuditd(ctx, p)
	if err != nil {
		return nil, err
	}
	return ipc.AuditSearchResponse{Entries: entries, Total: total}, nil
}

func handleLoginsList(ctx context.Context, req *ipc.Request) (any, error) {
	var p ipc.LoginsListRequest
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return nil, err
	}
	entries, total, err := listLogins(ctx, p, false)
	if err != nil {
		return nil, err
	}
	failed, _, err := listLogins(ctx, p, true)
	if err != nil {
		return nil, err
	}
	entries = append(entries, failed...)
	return ipc.LoginsListResponse{Entries: entries, Total: total}, nil
}

func handleSudoList(ctx context.Context, req *ipc.Request) (any, error) {
	var p ipc.SudoListRequest
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return nil, err
	}
	entries, total, err := listSudo(ctx, p)
	if err != nil {
		return nil, err
	}
	return ipc.SudoListResponse{Entries: entries, Total: total}, nil
}
