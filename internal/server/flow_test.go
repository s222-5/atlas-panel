package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

// readBody decodes a JSON response body into a map for assertions.
func readBody(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return m
}

func TestHealthHasSecurityHeaders(t *testing.T) {
	ts, _, _ := newTestEnv(t)
	resp := doReq(t, http.MethodGet, ts.URL+"/api/health", "", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health: got %d", resp.StatusCode)
	}
	for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Content-Security-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing security header %s", h)
		}
	}
}

func TestSetupLoginLogoutFlow(t *testing.T) {
	ts, setup, _ := newTestEnv(t)

	// 1. Setup is initially needed.
	resp := doReq(t, http.MethodGet, ts.URL+"/api/setup/status", "", nil, "")
	if got := readBody(t, resp)["needed"]; got != true {
		t.Fatalf("expected needed=true, got %v", got)
	}

	// 2. Setup without CSRF is rejected.
	csrf := fetchCSRF(t, ts)
	resp = doReq(t, http.MethodPost, ts.URL+"/api/setup",
		`{"token":"x","username":"root","password":"correct horse battery staple"}`, nil, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("setup without csrf: got %d, want 403", resp.StatusCode)
	}

	// 3. Setup with a wrong token is rejected.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/setup",
		`{"token":"wrong-token-value","username":"root","password":"correct horse battery staple"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("setup with bad token: got %d, want 403", resp.StatusCode)
	}

	// 4. Valid setup creates the superuser and starts a session.
	session, _ := completeSetup(t, ts, setup)

	// 5. Setup cannot run twice.
	resp = doReq(t, http.MethodGet, ts.URL+"/api/setup/status", "", nil, "")
	if got := readBody(t, resp)["needed"]; got != false {
		t.Fatalf("expected needed=false after setup, got %v", got)
	}

	// 6. /api/me works with the session and reports the superuser.
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me", "", []*http.Cookie{session}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me with session: got %d", resp.StatusCode)
	}
	if got := readBody(t, resp)["username"]; got != "root" {
		t.Fatalf("username = %v, want root", got)
	}

	// 7. /api/me rejects anonymous callers.
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me", "", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me anonymous: got %d, want 401", resp.StatusCode)
	}

	// 8. Logout destroys the session.
	logoutCSRF := fetchCSRF(t, ts)
	resp = doReq(t, http.MethodPost, ts.URL+"/api/logout", "",
		[]*http.Cookie{session, logoutCSRF}, logoutCSRF.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout: got %d", resp.StatusCode)
	}
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me", "", []*http.Cookie{session}, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout: got %d, want 401", resp.StatusCode)
	}
}
