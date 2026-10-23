package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestUserManagementFlow(t *testing.T) {
	ts, setup, _ := newTestEnv(t)
	suSession, _ := completeSetup(t, ts, setup)
	csrf := fetchCSRF(t, ts)

	// 1. List users as Superuser -> should contain 1 user (the superuser)
	resp := doReq(t, http.MethodGet, ts.URL+"/api/users", "",
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list users: got %d, want 200", resp.StatusCode)
	}

	var listResp struct {
		Users []userSummary `json:"users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		t.Fatalf("decode list users: %v", err)
	}
	if len(listResp.Users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(listResp.Users))
	}
	suID := listResp.Users[0].ID

	// 2. Create a new user (admin)
	createBody := `{"username":"bob","password":"password123","role":"admin"}`
	resp = doReq(t, http.MethodPost, ts.URL+"/api/users", createBody,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create user: got %d, want 201", resp.StatusCode)
	}

	var createdUser userSummary
	if err := json.NewDecoder(resp.Body).Decode(&createdUser); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	if createdUser.Username != "bob" || createdUser.Role != "admin" {
		t.Fatalf("unexpected created user: %+v", createdUser)
	}

	// 3. Login as the newly created user
	resp = doReq(t, http.MethodPost, ts.URL+"/api/login",
		`{"username":"bob","password":"password123"}`,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login as new user: got %d, want 200", resp.StatusCode)
	}
	bobSession := cookieNamed(t, resp, sessionCookie)

	// 4. Bob (admin, not superuser) tries to list users -> forbidden 403
	resp = doReq(t, http.MethodGet, ts.URL+"/api/users", "",
		[]*http.Cookie{bobSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin list users: got %d, want 403", resp.StatusCode)
	}

	// 5. Update Bob's role to user
	updateRoleBody := `{"id":"` + createdUser.ID + `","role":"user"}`
	resp = doReq(t, http.MethodPost, ts.URL+"/api/users/role", updateRoleBody,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update role: got %d, want 200", resp.StatusCode)
	}

	// 6. Reset Bob's password
	resetBody := `{"id":"` + createdUser.ID + `","password":"newpassword456"}`
	resp = doReq(t, http.MethodPost, ts.URL+"/api/users/password", resetBody,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset password: got %d, want 200", resp.StatusCode)
	}

	// 7. Old Bob session should be revoked now
	resp = doReq(t, http.MethodGet, ts.URL+"/api/me", "",
		[]*http.Cookie{bobSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bob old session should be revoked: got %d, want 401", resp.StatusCode)
	}

	// 8. Superuser cannot delete himself
	delSelfBody := `{"id":"` + suID + `"}`
	resp = doReq(t, http.MethodPost, ts.URL+"/api/users/delete", delSelfBody,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete self: got %d, want 400", resp.StatusCode)
	}

	// 9. Delete Bob
	delBobBody := `{"id":"` + createdUser.ID + `"}`
	resp = doReq(t, http.MethodPost, ts.URL+"/api/users/delete", delBobBody,
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete bob: got %d, want 200", resp.StatusCode)
	}

	// 10. List users again -> only superuser remains
	resp = doReq(t, http.MethodGet, ts.URL+"/api/users", "",
		[]*http.Cookie{suSession, csrf}, csrf.Value)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list users final: got %d, want 200", resp.StatusCode)
	}
	var finalUsers struct {
		Users []userSummary `json:"users"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&finalUsers)
	if len(finalUsers.Users) != 1 {
		t.Fatalf("expected 1 user left, got %d", len(finalUsers.Users))
	}
}
