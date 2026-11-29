package server

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMePasswordFlow(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	suSession, csrf := completeSetup(t, ts, setup)

	const correctPw = "correct horse battery staple"
	const newPw = "newpassword-long-enough"

	// 1. Wrong current password -> 403
	resp := doReq(t, http.MethodPost, ts.URL+"/api/me/password",
		`{"current_password":"wrongpassword","new_password":"`+newPw+`"}`,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong password: got %d, want 403", resp.StatusCode)
	}

	// 2. Short new password -> 400
	resp = doReq(t, http.MethodPost, ts.URL+"/api/me/password",
		`{"current_password":"`+correctPw+`","new_password":"short"}`,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("short password: got %d, want 400", resp.StatusCode)
	}

	// 3. Valid change -> 200
	resp = doReq(t, http.MethodPost, ts.URL+"/api/me/password",
		`{"current_password":"`+correctPw+`","new_password":"`+newPw+`"}`,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid password change: got %d, want 200", resp.StatusCode)
	}

	// 4. Old password fails to log in
	resp = doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"`+correctPw+`"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password login: got %d, want 401", resp.StatusCode)
	}

	// 5. New password succeeds
	resp = doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"`+newPw+`"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new password login: got %d, want 200", resp.StatusCode)
	}
}

func TestMeTOTPFlow(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	suSession, csrf := completeSetup(t, ts, setup)

	// 1. Setup -> returns secret, uri, recovery_codes
	resp := doReq(t, http.MethodGet, ts.URL+"/api/me/totp/setup", "",
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("totp setup: got %d, want 200", resp.StatusCode)
	}
	var setupResp struct {
		Secret        string   `json:"secret"`
		URI           string   `json:"uri"`
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&setupResp); err != nil {
		t.Fatalf("decode totp setup: %v", err)
	}
	if setupResp.Secret == "" || len(setupResp.RecoveryCodes) != 8 {
		t.Fatalf("invalid totp setup response: %+v", setupResp)
	}

	// 2. Enable with invalid code -> 400
	enableBody := map[string]any{
		"secret":         setupResp.Secret,
		"code":           "000000",
		"recovery_codes": setupResp.RecoveryCodes,
	}
	b, _ := json.Marshal(enableBody)
	resp = doReq(t, http.MethodPost, ts.URL+"/api/me/totp/enable", string(b),
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	// Unless 000000 happens to be valid (1 in a million), expect 400
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("enable with invalid code: got %d, want 400", resp.StatusCode)
	}

	// 3. Recovery codes endpoint is accessible even before TOTP enabled
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me/totp/codes", "",
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get totp codes: got %d, want 200", resp.StatusCode)
	}
}

func TestSessionManagement(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	sess1, csrf := completeSetup(t, ts, setup)

	const pw = "correct horse battery staple"

	// Login again to create a second session
	resp := doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"root","password":"`+pw+`"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second login: got %d, want 200", resp.StatusCode)
	}
	sess2 := cookieNamed(t, resp, sessionCookie)

	// List sessions using sess2
	resp = doReq(t, http.MethodGet, ts.URL+"/api/sessions", "",
		[]*http.Cookie{sess2, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list sessions: got %d, want 200", resp.StatusCode)
	}
	var listResp struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(listResp.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(listResp.Sessions))
	}

	var otherID string
	for _, s := range listResp.Sessions {
		if !s.IsCurrent {
			otherID = s.ID
		}
	}
	if otherID == "" {
		t.Fatal("could not find other session")
	}

	// Revoke sess1
	resp = doReq(t, http.MethodPost, ts.URL+"/api/sessions/revoke",
		`{"id":"`+otherID+`"}`,
		[]*http.Cookie{sess2, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke session: got %d, want 200", resp.StatusCode)
	}

	// sess1 should now be invalid
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me", "",
		[]*http.Cookie{sess1, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sess1 after revoke: got %d, want 401", resp.StatusCode)
	}

	// Revoke others with sess2 -> 200
	resp = doReq(t, http.MethodPost, ts.URL+"/api/sessions/revoke_others", "",
		[]*http.Cookie{sess2, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke others: got %d, want 200", resp.StatusCode)
	}
}

func TestFileStreamRange(t *testing.T) {
	env := newFilesTestEnv(t)
	ts := env.ts
	suSession := env.session

	// Write a sample file directly to the filesystem (root is the allowed dir)
	testData := "0123456789ABCDEFGHIJ" // 20 bytes
	testFile := filepath.Join(env.root, "sample.txt")
	if err := os.WriteFile(testFile, []byte(testData), 0o644); err != nil {
		t.Fatalf("write sample file: %v", err)
	}

	// 1. Full stream request without range
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/files/stream?path="+testFile, nil)
	req.AddCookie(suSession)
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("stream full: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stream full status: got %d, want 200", res.StatusCode)
	}
	if res.Header.Get("Accept-Ranges") != "bytes" {
		t.Errorf("missing Accept-Ranges: bytes, got %q", res.Header.Get("Accept-Ranges"))
	}
	body, _ := io.ReadAll(res.Body)
	if string(body) != testData {
		t.Errorf("stream full body: got %q, want %q", string(body), testData)
	}

	// 2. HTTP Range request: bytes=0-4 (first 5 bytes)
	reqRange, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/files/stream?path="+testFile, nil)
	reqRange.AddCookie(suSession)
	reqRange.Header.Set("Range", "bytes=0-4")
	resRange, err := client.Do(reqRange)
	if err != nil {
		t.Fatalf("stream range: %v", err)
	}
	defer resRange.Body.Close()
	if resRange.StatusCode != http.StatusPartialContent {
		t.Fatalf("stream range status: got %d, want 206 Partial Content", resRange.StatusCode)
	}
	if resRange.Header.Get("Content-Range") != "bytes 0-4/20" {
		t.Errorf("Content-Range: got %q, want 'bytes 0-4/20'", resRange.Header.Get("Content-Range"))
	}
	bodyRange, _ := io.ReadAll(resRange.Body)
	if string(bodyRange) != "01234" {
		t.Errorf("stream range body: got %q, want '01234'", string(bodyRange))
	}
}
