package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/atlas-panel/atlas/internal/audit"
	"github.com/atlas-panel/atlas/internal/auth"
	"github.com/atlas-panel/atlas/internal/config"
	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/rootmode"
)

// newTestEnv boots a full panel server against a temporary data directory.
func newTestEnv(t *testing.T) (*httptest.Server, *auth.SetupManager, *db.Store) {
	t.Helper()

	cfg := config.DefaultConfig()
	cfg.DataDir = t.TempDir()

	store, err := db.Init(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	setup := auth.NewSetupManager(store, cfg.DataDir)
	sessions := auth.NewSessionManager(store, cfg.SessionLifetime, cfg.InactivityTimeout)
	auditLogger := audit.NewLogger(store)
	root := rootmode.NewManager(store, cfg.RootModeDefaultDuration)

	srv, err := New(Options{
		Cfg:      cfg,
		Store:    store,
		Sessions: sessions,
		Setup:    setup,
		Audit:    auditLogger,
		Root:     root,
	})
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, setup, store
}

// doReq issues a request with explicit cookies and optional CSRF header.
// The test client has no cookie jar, so state is passed manually.
func doReq(t *testing.T, method, url, body string, cookies []*http.Cookie, csrf string) *http.Response {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if csrf != "" {
		req.Header.Set(csrfHeader, csrf)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// cookieNamed extracts one cookie from a response.
func cookieNamed(t *testing.T, resp *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("response did not set cookie %q", name)
	return nil
}

// fetchCSRF performs a GET to obtain the double-submit CSRF cookie.
func fetchCSRF(t *testing.T, ts *httptest.Server) *http.Cookie {
	t.Helper()
	resp := doReq(t, http.MethodGet, ts.URL+"/api/setup/status", "", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup status: got %d", resp.StatusCode)
	}
	return cookieNamed(t, resp, csrfCookie)
}

// completeSetup runs the whole first-run flow and returns the session cookie.
func completeSetup(t *testing.T, ts *httptest.Server, setup *auth.SetupManager) (*http.Cookie, *http.Cookie) {
	t.Helper()
	csrf := fetchCSRF(t, ts)

	token, err := setup.GenerateSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	body := `{"token":"` + token + `","username":"root","password":"correct horse battery staple"}`
	resp := doReq(t, http.MethodPost, ts.URL+"/api/setup", body,
		[]*http.Cookie{csrf}, csrf.Value)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup: got %d", resp.StatusCode)
	}
	return cookieNamed(t, resp, sessionCookie), cookieNamed(t, resp, csrfCookie)
}
