package ipc

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	return key
}

func TestSignVerifyRoundTrip(t *testing.T) {
	s, err := NewSigner(testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	req := &Request{ID: "req-1", Type: TypePing, UserID: "u1", Username: "alice"}
	s.Sign(req, time.Now())
	if req.MAC == "" {
		t.Fatal("Sign produced empty MAC")
	}
	if err := s.Verify(req); err != nil {
		t.Fatalf("Verify failed on freshly signed request: %v", err)
	}
}

func TestVerifyRejectsTamperedRequest(t *testing.T) {
	s, _ := NewSigner(testKey(t))
	req := &Request{ID: "req-1", Type: TypePing, Username: "alice"}
	s.Sign(req, time.Now())

	req.Username = "mallory" // tamper after signing
	if err := s.Verify(req); err != ErrBadMAC {
		t.Fatalf("expected ErrBadMAC, got %v", err)
	}
}

func TestVerifyRejectsStaleTimestamp(t *testing.T) {
	s, _ := NewSigner(testKey(t))
	req := &Request{ID: "req-1", Type: TypePing}
	s.Sign(req, time.Now().Add(-10*time.Minute))
	if err := s.Verify(req); err != ErrStaleMessage {
		t.Fatalf("expected ErrStaleMessage, got %v", err)
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	a, _ := NewSigner(testKey(t))
	other := testKey(t)
	other[0] ^= 0xff
	b, _ := NewSigner(other)

	req := &Request{ID: "req-1", Type: TypePing}
	a.Sign(req, time.Now())
	if err := b.Verify(req); err != ErrBadMAC {
		t.Fatalf("expected ErrBadMAC for wrong key, got %v", err)
	}
}

func TestLoadOrCreateKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ipc.key")
	k1, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(k1) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(k1))
	}
	k2, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(k1) != string(k2) {
		t.Fatal("second load returned a different key")
	}
}

func TestLoadKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ipc.key")

	// LoadKey must never create the file — the panel owns key creation.
	if _, err := LoadKey(path); err == nil {
		t.Fatal("LoadKey(missing) = nil, want error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("LoadKey created a key file")
	}

	want, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadKey(path)
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	if string(got) != string(want) {
		t.Fatal("LoadKey returned a different key")
	}

	// A corrupt file must fail closed.
	if err := os.WriteFile(path, []byte("not-hex"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKey(path); err == nil {
		t.Fatal("LoadKey(corrupt) = nil, want error")
	}
}

// startTestServer boots a helper server on a short socket path and returns
// the client plus a cancel func.
func startTestServer(t *testing.T) (*Client, context.CancelFunc) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "s.sock")

	srv, err := NewServer(sock, testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	srv.Register(TypePing, func(ctx context.Context, req *Request) (any, error) {
		return PingResponse{PID: 42, GOOS: "test", GOARCH: "test", Version: "unit"}, nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := srv.ListenAndServe(ctx); err != nil {
			t.Errorf("ListenAndServe: %v", err)
		}
	}()

	cl, err := NewClient(sock, testKey(t))
	if err != nil {
		cancel()
		t.Fatal(err)
	}

	// Wait until the socket accepts a signed round trip.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := cl.Call(context.Background(), RequestMeta{},
			TypePing, nil, nil); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("helper socket never became ready")
		}
		time.Sleep(20 * time.Millisecond)
	}

	stop := func() {
		cancel()
		<-done
	}
	return cl, stop
}

func TestCallPing(t *testing.T) {
	cl, stop := startTestServer(t)
	defer stop()

	var out PingResponse
	err := cl.Call(context.Background(), RequestMeta{UserID: "u1", Username: "alice"},
		TypePing, PingRequest{}, &out)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if out.PID != 42 || out.Version != "unit" {
		t.Fatalf("unexpected payload: %+v", out)
	}
}

func TestCallUnknownType(t *testing.T) {
	cl, stop := startTestServer(t)
	defer stop()

	err := cl.Call(context.Background(), RequestMeta{}, Type("nope"), nil, nil)
	if err == nil {
		t.Fatal("expected error for unknown type")
	}
}

func TestCallHelperUnavailable(t *testing.T) {
	cl, err := NewClient(filepath.Join(t.TempDir(), "missing.sock"), testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	err = cl.Call(context.Background(), RequestMeta{}, TypePing, nil, nil)
	if err != ErrHelperUnavailable {
		t.Fatalf("expected ErrHelperUnavailable, got %v", err)
	}
}
