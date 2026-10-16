package services

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atlas-panel/atlas/internal/ipc"
)

// TestHelperRootGate verifies the helper refuses service actions unless the
// panel marked the request as running in root mode (design doc §4).
func TestHelperRootGate(t *testing.T) {
	key := make([]byte, 64)
	for i := range key {
		key[i] = byte(i)
	}
	// Short path: unix socket paths are length-capped on some platforms.
	sockDir, err := os.MkdirTemp("", "atlas-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "h.sock")

	srv, err := ipc.NewServer(sock, key)
	if err != nil {
		t.Fatal(err)
	}
	Register(srv, NewManager((&fakeRunner{}).run))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("helper did not shut down")
		}
	})
	waitForSock(t, sock)

	client, err := ipc.NewClient(sock, key)
	if err != nil {
		t.Fatal(err)
	}

	// Listing works without root mode.
	var listResp ipc.ServiceListResponse
	if err := client.Call(context.Background(),
		ipc.RequestMeta{UserID: "u1", Username: "alice"},
		ipc.TypeServiceList, ipc.ServiceListRequest{}, &listResp); err != nil {
		t.Fatalf("list without root: %v", err)
	}
	if len(listResp.Units) != 1 {
		t.Fatalf("list units = %d, want 1", len(listResp.Units))
	}

	// Action without root mode is refused by the helper itself.
	var actResp ipc.ServiceActionResponse
	err = client.Call(context.Background(),
		ipc.RequestMeta{UserID: "u1", Username: "alice"},
		ipc.TypeServiceAction,
		ipc.ServiceActionRequest{Unit: "nginx.service", Action: "start"},
		&actResp)
	if err == nil || !strings.Contains(err.Error(), "root mode required") {
		t.Fatalf("action without root: err = %v, want root mode required", err)
	}

	// Action with root mode succeeds and reports state change.
	err = client.Call(context.Background(),
		ipc.RequestMeta{UserID: "u1", Username: "alice", RootMode: true},
		ipc.TypeServiceAction,
		ipc.ServiceActionRequest{Unit: "nginx.service", Action: "start"},
		&actResp)
	if err != nil {
		t.Fatalf("action with root: %v", err)
	}
	if actResp.Before.Active || !actResp.After.Active {
		t.Errorf("before/after active = %v/%v, want false/true",
			actResp.Before.Active, actResp.After.Active)
	}
	if !actResp.Reversible {
		t.Error("start must be reversible")
	}
}

func waitForSock(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("unix", path, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("helper socket %s not ready", path)
}
