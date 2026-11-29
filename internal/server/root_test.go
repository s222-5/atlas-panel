package server

import (
	"net/http"
	"testing"

	"github.com/atlas-panel/atlas/internal/models"
)

func TestRootModeStartEnd(t *testing.T) {
	ts, setup, store := newTestEnv(t)
	session, csrf := completeSetup(t, ts, setup)

	// Initially no root session.
	resp := doReq(t, http.MethodGet, ts.URL+"/api/me", "", []*http.Cookie{session}, "")
	if got := readBody(t, resp)["root_active"]; got != false {
		t.Fatalf("initial root_active = %v, want false", got)
	}

	// Wrong password is refused with 401.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"wrong"}`, []*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad password: got %d, want 401", resp.StatusCode)
	}

	// Correct password starts root mode.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"correct horse battery staple"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root start: got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if body["root_active"] != true {
		t.Fatalf("root_active = %v, want true", body["root_active"])
	}
	if secs, ok := body["root_seconds"].(float64); !ok || secs <= 0 {
		t.Fatalf("root_seconds = %v, want > 0", body["root_seconds"])
	}

	// /api/me reflects the active session.
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me", "", []*http.Cookie{session}, "")
	if got := readBody(t, resp)["root_active"]; got != true {
		t.Fatalf("me root_active = %v, want true", got)
	}

	// Immediate termination ("Şimdi bitir", §7).
	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/end", "",
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root end: got %d", resp.StatusCode)
	}
	if got := readBody(t, resp)["root_active"]; got != false {
		t.Fatalf("after end root_active = %v, want false", got)
	}

	// Audit recorded ROOT_MODE_START (success + failure) and ROOT_MODE_END.
	var sawStart, sawEnd, sawFail bool
	for _, entry := range store.AllAuditLogs() {
		switch entry.EventCode {
		case models.EventRootModeStart:
			if entry.Status == "success" {
				sawStart = true
			}
			if entry.Status == "failure" {
				sawFail = true
			}
		case models.EventRootModeEnd:
			if entry.Status == "success" {
				sawEnd = true
			}
		}
	}
	if !sawStart || !sawEnd || !sawFail {
		t.Errorf("audit: start=%v end=%v fail=%v, want all true", sawStart, sawEnd, sawFail)
	}
}

func TestRootReauthLockout(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	session, csrf := completeSetup(t, ts, setup)

	// Same policy as login: 5 failures inside 15 minutes lock the key.
	for i := 1; i <= 5; i++ {
		resp := doReq(t, http.MethodPost, ts.URL+"/api/root/start",
			`{"password":"wrong"}`, []*http.Cookie{session, csrf}, csrf.Value)
		want := http.StatusUnauthorized
		if i == 5 {
			want = http.StatusTooManyRequests
		}
		if resp.StatusCode != want {
			t.Fatalf("attempt %d: got %d, want %d", i, resp.StatusCode, want)
		}
	}

	// Locked out even with the correct password.
	resp := doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"correct horse battery staple"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("locked attempt: got %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("429 must carry Retry-After")
	}
}

func TestRootRequiresAuthAndCSRF(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	session, _ := completeSetup(t, ts, setup)

	resp := doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"x"}`, nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous: got %d, want 401", resp.StatusCode)
	}

	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"x"}`, []*http.Cookie{session}, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("without csrf: got %d, want 403", resp.StatusCode)
	}
}

func TestRootModeRoleGate(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	superuser, csrf := completeSetup(t, ts, setup)

	for _, tc := range []struct {
		role models.Role
		want int
	}{
		{models.RoleUser, http.StatusForbidden},
		{models.RoleAdmin, http.StatusOK},
	} {
		t.Run(string(tc.role), func(t *testing.T) {
			username := "root-test-" + string(tc.role)
			resp := doReq(t, http.MethodPost, ts.URL+"/api/users",
				`{"username":"`+username+`","password":"root-test-password","role":"`+string(tc.role)+`"}`,
				[]*http.Cookie{superuser, csrf}, csrf.Value)
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("create account: got %d, want 201", resp.StatusCode)
			}
			resp = doReq(t, http.MethodPost, ts.URL+"/api/login",
				`{"username":"`+username+`","password":"root-test-password"}`, []*http.Cookie{csrf}, csrf.Value)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("login: got %d, want 200", resp.StatusCode)
			}
			session := cookieNamed(t, resp, sessionCookie)
			loginCSRF := cookieNamed(t, resp, csrfCookie)
			resp = doReq(t, http.MethodPost, ts.URL+"/api/root/start",
				`{"password":"root-test-password"}`, []*http.Cookie{session, loginCSRF}, loginCSRF.Value)
			if resp.StatusCode != tc.want {
				t.Fatalf("root start: got %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestRootModeWithDuration(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	session, csrf := completeSetup(t, ts, setup)

	// Start with integer duration 900
	resp := doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"correct horse battery staple","duration":900}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root start with int duration: got %d, want 200", resp.StatusCode)
	}
	body := readBody(t, resp)
	if secs, ok := body["root_seconds"].(float64); !ok || secs < 890 || secs > 900 {
		t.Fatalf("root_seconds = %v, want ~900", body["root_seconds"])
	}

	// End root mode
	doReq(t, http.MethodPost, ts.URL+"/api/root/end", "", []*http.Cookie{session, csrf}, csrf.Value)

	// Start with string duration "300"
	resp = doReq(t, http.MethodPost, ts.URL+"/api/root/start",
		`{"password":"correct horse battery staple","duration":"300"}`,
		[]*http.Cookie{session, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root start with string duration: got %d, want 200", resp.StatusCode)
	}
	body = readBody(t, resp)
	if secs, ok := body["root_seconds"].(float64); !ok || secs < 290 || secs > 300 {
		t.Fatalf("root_seconds = %v, want ~300", body["root_seconds"])
	}
}
