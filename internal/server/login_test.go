package server

import (
	"net/http"
	"testing"

	"github.com/atlas-panel/atlas/internal/auth"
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

// A legacy PBKDF2 hash must verify and then be transparently upgraded to the
// current argon2id parameters on the next successful login (rehash-on-login).
func TestLoginRehashesLegacyHash(t *testing.T) {
	ts, setup, store := newTestEnv(t)
	completeSetup(t, ts, setup)

	// Downgrade the superuser to the pre-argon2id PBKDF2 format.
	user, err := store.GetUserByUsername("root")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	legacyHash, legacySalt, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	user.PasswordHash = legacyHash
	user.Salt = legacySalt
	if err := store.UpdateUser(*user); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if !auth.NeedsRehash(user.PasswordHash) {
		t.Fatal("legacy hash not flagged for rehash")
	}

	csrf := fetchCSRF(t, ts)
	resp := doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"correct horse battery staple"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login with legacy hash: got %d, want 200", resp.StatusCode)
	}

	// The stored hash must now be argon2id PHC with no separate salt.
	upgraded, err := store.GetUserByUsername("root")
	if err != nil {
		t.Fatalf("GetUserByUsername after login: %v", err)
	}
	if !auth.IsArgon2id(upgraded.PasswordHash) {
		t.Fatalf("password hash not upgraded: %q", upgraded.PasswordHash)
	}
	if upgraded.Salt != "" {
		t.Fatalf("salt not cleared: %q", upgraded.Salt)
	}
	if auth.NeedsRehash(upgraded.PasswordHash) {
		t.Fatal("upgraded hash still flagged for rehash")
	}
	if !auth.VerifyPassword("correct horse battery staple", upgraded.PasswordHash, upgraded.Salt) {
		t.Fatal("upgraded hash does not verify the password")
	}
}
