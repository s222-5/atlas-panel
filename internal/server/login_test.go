package server

import (
	"net/http"
	"testing"
)

func TestLoginSuccessAndLockout(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	session, _ := completeSetup(t, ts, setup)
	_ = session // keep the superuser established

	csrf := fetchCSRF(t, ts)
	loginBody := `{"username":"root","password":"wrong-password-12345"}`

	// Four plain failures.
	for i := 1; i <= 4; i++ {
		resp := doReq(t, http.MethodPost, ts.URL+"/api/login", loginBody,
			[]*http.Cookie{csrf}, csrf.Value)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("failure %d: got %d, want 401", i, resp.StatusCode)
		}
	}

	// Fifth failure trips the lockout.
	resp := doReq(t, http.MethodPost, ts.URL+"/api/login", loginBody,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("fifth failure: got %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("lockout response missing Retry-After")
	}

	// Even correct credentials are rejected while locked.
	resp = doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"correct horse battery staple"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("locked correct login: got %d, want 429", resp.StatusCode)
	}
}

func TestLoginCorrectCredentials(t *testing.T) {
	ts, setup, store := newTestEnv(t)
	completeSetup(t, ts, setup)
	_ = store

	csrf := fetchCSRF(t, ts)
	resp := doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"correct horse battery staple"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid login: got %d, want 200", resp.StatusCode)
	}
	if cookieNamed(t, resp, sessionCookie).Value == "" {
		t.Fatal("valid login did not set a session cookie")
	}
}

func TestLoginCSRFEnforced(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	completeSetup(t, ts, setup)

	// No CSRF cookie/header at all.
	resp := doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"correct horse battery staple"}`, nil, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("login without csrf: got %d, want 403", resp.StatusCode)
	}

	// Cookie present but header missing/mismatched.
	csrf := fetchCSRF(t, ts)
	resp = doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"correct horse battery staple"}`,
		[]*http.Cookie{csrf}, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("login with missing header: got %d, want 403", resp.StatusCode)
	}
}
