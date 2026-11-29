package system

import (
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Validation tests
// ---------------------------------------------------------------------------

func TestValidateLimit(t *testing.T) {
	tests := []struct {
		input   int
		want    int
		wantErr bool
		errMsg  string
	}{
		{0, 50, false, ""},
		{1, 1, false, ""},
		{50, 50, false, ""},
		{100, 100, false, ""},
		{200, 200, false, ""},
		{201, 0, true, "limit must be between 1 and 200"},
		{-1, 50, false, ""},
		{1000000, 0, true, "limit must be between 1 and 200"},
	}
	for _, tt := range tests {
		got, err := validateLimit(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("validateLimit(%d): expected error, got nil", tt.input)
			} else if err.Error() != tt.errMsg {
				t.Errorf("validateLimit(%d): error = %q, want %q", tt.input, err.Error(), tt.errMsg)
			}
		} else {
			if err != nil {
				t.Errorf("validateLimit(%d): unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("validateLimit(%d) = %d, want %d", tt.input, got, tt.want)
			}
		}
	}
}

func TestValidateOffset(t *testing.T) {
	tests := []struct {
		input   int
		want    int
		wantErr bool
	}{
		{0, 0, false},
		{1, 1, false},
		{100, 100, false},
		{-1, 0, true},
	}
	for _, tt := range tests {
		got, err := validateOffset(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("validateOffset(%d): expected error, got nil", tt.input)
			}
		} else {
			if err != nil {
				t.Errorf("validateOffset(%d): unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("validateOffset(%d) = %d, want %d", tt.input, got, tt.want)
			}
		}
	}
}

func TestValidateUser(t *testing.T) {
	valid := []string{"", "john", "root", "user.name", "user-name", "user_name", "1000", "0"}
	invalid := []string{"john; rm -rf /", "$(whoami)", "john $(id)", "../../etc/passwd", "a very long username that exceeds sixty four characters limit invalid invalid invalid invalid invalid"}
	for _, u := range valid {
		if err := validateUser(u); err != nil {
			t.Errorf("validateUser(%q): unexpected error: %v", u, err)
		}
	}
	for _, u := range invalid {
		if err := validateUser(u); err == nil {
			t.Errorf("validateUser(%q): expected error, got nil", u)
		}
	}
}

func TestValidateTime(t *testing.T) {
	valid := []string{"", "2024-01-01T00:00:00Z", "2024-10-15T10:30:00+03:00", "2024-10-15T10:30:00-05:00"}
	invalid := []string{"2024-01-01", "10:00:00", "not-a-time", "2024-13-01T00:00:00Z", "$(date)"}
	for _, tstr := range valid {
		if err := validateTime(tstr); err != nil {
			t.Errorf("validateTime(%q): unexpected error: %v", tstr, err)
		}
	}
	for _, tstr := range invalid {
		if err := validateTime(tstr); err == nil {
			t.Errorf("validateTime(%q): expected error, got nil", tstr)
		}
	}
}

func TestValidateKeyword(t *testing.T) {
	if err := validateKeyword(""); err != nil {
		t.Errorf("validateKeyword(\"\"): unexpected error: %v", err)
	}
	if err := validateKeyword("ls"); err != nil {
		t.Errorf("validateKeyword(\"ls\"): unexpected error: %v", err)
	}
	if err := validateKeyword("rm -rf /"); err != nil {
		t.Errorf("validateKeyword(\"rm -rf /\"): unexpected error: %v", err)
	}
	long := strings.Repeat("a", 201)
	if err := validateKeyword(long); err == nil {
		t.Errorf("validateKeyword(long): expected error, got nil")
	}
	if err := validateKeyword("ls\nrm"); err == nil {
		t.Errorf("validateKeyword(newline): expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// audit.search parser tests
// ---------------------------------------------------------------------------

func TestParseAuditSearchOutput(t *testing.T) {
	input := `type=SYSCALL msg=audit(1716452832.123:456): arch=c000003e syscall=59 success=yes exit=0 a0=1 a1=2 items=1 ppid=1234 pid=5678 auid=1000 uid=0 gid=0 euid=0 suid=0 fsuid=0 egid=0 sgid=0 fsgid=0 tty=pts0 ses=1 key="komutlar" comm="bash" exe="/usr/bin/bash"
type=EXECVE msg=audit(1716452832.123:456): argc=3 a0="bash" a1="-c" a2="ls -la /etc"
type=SYSCALL msg=audit(1716452833.456:457): arch=c000003e syscall=59 success=no exit=1 a0=1 a1=2 items=0 ppid=1235 pid=5679 auid=1001 uid=1000 gid=1000 euid=1000 suid=0 fsuid=0 egid=0 sgid=0 fsgid=0 tty=pts1 ses=2 key="komutlar" comm="cat" exe="/usr/bin/cat"
type=EXECVE msg=audit(1716452833.456:457): argc=2 a0="cat" a1="/etc/shadow"
type=SYSCALL msg=audit(1716452834.789:458): arch=c000003e syscall=59 success=yes exit=0 a0=1 items=0 ppid=1236 pid=5680 auid=1002 uid=0 gid=0 euid=0 suid=0 fsuid=0 egid=0 sgid=0 fsgid=0 tty=pts2 ses=3 comm="sudo" exe="/usr/bin/sudo"
`

	entries, err := parseAuditSearchOutput(input)
	if err != nil {
		t.Fatalf("parseAuditSearchOutput: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("parseAuditSearchOutput: got %d entries, want 3", len(entries))
	}

	if entries[0].AUID != "1000" {
		t.Errorf("entries[0].AUID = %q, want %q", entries[0].AUID, "1000")
	}
	if entries[0].UID != "0" {
		t.Errorf("entries[0].UID = %q, want %q", entries[0].UID, "0")
	}
	if entries[0].EUID != "0" {
		t.Errorf("entries[0].EUID = %q, want %q", entries[0].EUID, "0")
	}
	if entries[0].Exe != "/usr/bin/bash" {
		t.Errorf("entries[0].Exe = %q, want %q", entries[0].Exe, "/usr/bin/bash")
	}
	if entries[0].Args != "bash -c ls -la /etc" {
		t.Errorf("entries[0].Args = %q, want %q", entries[0].Args, "bash -c ls -la /etc")
	}
	if !entries[0].Success {
		t.Errorf("entries[0].Success = %v, want true", entries[0].Success)
	}
	if !entries[0].Privileged {
		t.Errorf("entries[0].Privileged = %v, want true", entries[0].Privileged)
	}

	if entries[1].UID != "1000" {
		t.Errorf("entries[1].UID = %q, want %q", entries[1].UID, "1000")
	}
	if entries[1].EUID != "1000" {
		t.Errorf("entries[1].EUID = %q, want %q", entries[1].EUID, "1000")
	}
	if entries[1].Success {
		t.Errorf("entries[1].Success = %v, want false", entries[1].Success)
	}
	if entries[1].Privileged {
		t.Errorf("entries[1].Privileged = %v, want false", entries[1].Privileged)
	}

	if entries[2].Exe != "/usr/bin/sudo" {
		t.Errorf("entries[2].Exe = %q, want %q", entries[2].Exe, "/usr/bin/sudo")
	}
	if !entries[2].Privileged {
		t.Errorf("entries[2].Privileged = %v, want true", entries[2].Privileged)
	}
}

func TestParseAuditSearchOutputEmpty(t *testing.T) {
	entries, err := parseAuditSearchOutput("")
	if err != nil {
		t.Fatalf("parseAuditSearchOutput: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("got %d entries, want 0", len(entries))
	}
}

func TestParseAuditSearchOutputNoSyscall(t *testing.T) {
	input := `type=PATH msg=audit(1716452832.123:456): item=0 name="/bin/ls"
type=CWD msg=audit(1716452832.123:456): cwd="/home/user"
`
	entries, err := parseAuditSearchOutput(input)
	if err != nil {
		t.Fatalf("parseAuditSearchOutput: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("got %d entries, want 0", len(entries))
	}
}

// ---------------------------------------------------------------------------
// logins parser tests
// ---------------------------------------------------------------------------

func TestParseLoginsOutput(t *testing.T) {
	input := `john     pts/0        192.168.1.100    Mon Oct  1 10:00:00 2024 - 11:00:00 2024  (01:00)
jane     pts/1        192.168.1.101    Mon Oct  1 09:00:00 2024 - 09:30:00 2024  (00:30)
reboot   system boot  5.15.0-generic   Mon Oct  1 08:00:00 2024 - 12:00:00 2024  (04:00)
wtmp begins Mon Oct  1 08:00:00 2024
`

	entries, err := parseLoginsOutput(input, false)
	if err != nil {
		t.Fatalf("parseLoginsOutput: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(entries))
	}

	if entries[0].User != "john" {
		t.Errorf("entries[0].User = %q, want %q", entries[0].User, "john")
	}
	if entries[0].TTY != "pts/0" {
		t.Errorf("entries[0].TTY = %q, want %q", entries[0].TTY, "pts/0")
	}
	if entries[0].Host != "192.168.1.100" {
		t.Errorf("entries[0].Host = %q, want %q", entries[0].Host, "192.168.1.100")
	}
	if !entries[0].Success {
		t.Errorf("entries[0].Success = %v, want true", entries[0].Success)
	}
	if entries[0].Type != "login" {
		t.Errorf("entries[0].Type = %q, want %q", entries[0].Type, "login")
	}

	if entries[2].User != "reboot" {
		t.Errorf("entries[2].User = %q, want %q", entries[2].User, "reboot")
	}
	if entries[2].Type != "reboot" {
		t.Errorf("entries[2].Type = %q, want %q", entries[2].Type, "reboot")
	}
}

func TestParseLoginsOutputFailed(t *testing.T) {
	input := `john     pts/0        192.168.1.100    Mon Oct  1 10:00:00 2024
`
	entries, err := parseLoginsOutput(input, true)
	if err != nil {
		t.Fatalf("parseLoginsOutput: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	if entries[0].Type != "failed" {
		t.Errorf("entries[0].Type = %q, want %q", entries[0].Type, "failed")
	}
	if entries[0].Success {
		t.Errorf("entries[0].Success = %v, want false", entries[0].Success)
	}
}

func TestParseLoginLineTooShort(t *testing.T) {
	_, ok := parseLoginLine("john", false)
	if ok {
		t.Error("parseLoginLine(\"john\"): expected false, got true")
	}
}

func TestParseLastTime(t *testing.T) {
	got := parseLastTime([]string{"Oct", "1", "10:00:00", "2024"})
	if got == "" {
		t.Fatal("parseLastTime: got empty string")
	}
	if !strings.Contains(got, "10:00") {
		t.Errorf("parseLastTime: got %q, want to contain 10:00", got)
	}

	got = parseLastTime([]string{"Mon", "Oct", "1", "10:00:00", "2024"})
	if got == "" {
		t.Fatal("parseLastTime with weekday: got empty string")
	}

	got = parseLastTime([]string{"Oct", "1"})
	if got != "" {
		t.Errorf("parseLastTime(short): got %q, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// sudo parser tests
// ---------------------------------------------------------------------------

func TestParseSudoOutput(t *testing.T) {
	input := `Oct  1 10:00:01 server sudo: john : TTY=pts/0 ; PWD=/home/john ; USER=root ; COMMAND=/usr/bin/apt update
Oct  1 10:05:00 server sudo: jane : TTY=pts/1 ; PWD=/home/jane ; USER=root ; COMMAND=/bin/systemctl restart nginx
Oct  1 10:10:00 server su: root : TTY=pts/0 ; PWD=/root ; USER=root ; COMMAND=/bin/bash
`

	entries, err := parseSudoOutput(input)
	if err != nil {
		t.Fatalf("parseSudoOutput: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2 (su line should be skipped)", len(entries))
	}

	if entries[0].User != "john" {
		t.Errorf("entries[0].User = %q, want %q", entries[0].User, "john")
	}
	if entries[0].Command != "/usr/bin/apt update" {
		t.Errorf("entries[0].Command = %q, want %q", entries[0].Command, "/usr/bin/apt update")
	}
	if entries[0].TTY != "pts/0" {
		t.Errorf("entries[0].TTY = %q, want %q", entries[0].TTY, "pts/0")
	}
	if entries[0].CWD != "/home/john" {
		t.Errorf("entries[0].CWD = %q, want %q", entries[0].CWD, "/home/john")
	}

	if entries[1].User != "jane" {
		t.Errorf("entries[1].User = %q, want %q", entries[1].User, "jane")
	}
	if entries[1].Command != "/bin/systemctl restart nginx" {
		t.Errorf("entries[1].Command = %q, want %q", entries[1].Command, "/bin/systemctl restart nginx")
	}
}

func TestParseSudoLineNoSudo(t *testing.T) {
	_, ok := parseSudoLine("Oct  1 10:00:01 server sshd: john : TTY=pts/0 ; COMMAND=/bin/login")
	if ok {
		t.Error("parseSudoLine: expected false for non-sudo line, got true")
	}
}

// ---------------------------------------------------------------------------
// Injection / negative tests
// ---------------------------------------------------------------------------

// validateUser rejects shell metacharacters because user filters are passed
// as arguments to exec.Command without a shell.
func TestInjectionAttempts(t *testing.T) {
	injections := []string{
		"; rm -rf /",
		"$(whoami)",
		"$(cat /etc/passwd)",
		"`id`",
		"john && curl evil.com",
		"john | nc -l 4444",
		"john; whoami",
		"john $(date)",
		"john`id`",
		"../../../etc/passwd",
		"/bin/sh -c 'id'",
	}
	for _, inj := range injections {
		if err := validateUser(inj); err == nil {
			t.Errorf("validateUser(%q): expected injection error, got nil", inj)
		}
	}
}

// validateKeyword accepts printable ASCII (max 200 chars). Command injection
// is prevented by exec.Command without a shell; the keyword is passed as a
// single argument to ausearch, never interpreted by a shell.
func TestKeywordAllowsPrintableASCII(t *testing.T) {
	valid := []string{
		"; rm -rf /",
		"$(whoami)",
		"`id`",
		"john && curl evil.com",
		"john | nc -l 4444",
		"john; whoami",
		"../../../etc/passwd",
		"/bin/sh -c 'id'",
		"ls -la /etc",
		"komutlar",
	}
	for _, kw := range valid {
		if err := validateKeyword(kw); err != nil {
			t.Errorf("validateKeyword(%q): unexpected error: %v", kw, err)
		}
	}
}

func TestLimitInjection(t *testing.T) {
	if _, err := validateLimit(999999); err == nil {
		t.Error("validateLimit(999999): expected error, got nil")
	}
	got, err := validateLimit(-1)
	if err != nil {
		t.Errorf("validateLimit(-1): unexpected error: %v", err)
	}
	if got != 50 {
		t.Errorf("validateLimit(-1) = %d, want 50", got)
	}
}

func TestTimeInjection(t *testing.T) {
	badTimes := []string{
		"2024-01-01 $(rm -rf /)",
		"2024-01-01; rm -rf /",
		"2024-01-01`id`",
		"2024-13-01T00:00:00Z",
		"not-a-date",
	}
	for _, tstr := range badTimes {
		if err := validateTime(tstr); err == nil {
			t.Errorf("validateTime(%q): expected error, got nil", tstr)
		}
	}
}
