package readiness

import (
	"net"
	"os"
	"testing"
	"time"
)

func TestNotifyOnAccept(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "atlas-ready")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := dir + "/notify"
	t.Setenv("NOTIFY_SOCKET", path)
	server, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	listener := &Listener{Listener: ln}
	go func() {
		c, e := listener.Accept()
		if e == nil {
			c.Close()
		}
	}()
	server.SetReadDeadline(time.Now().Add(2 * time.Second))
	var b [32]byte
	n, err := server.Read(b[:])
	if err != nil || string(b[:n]) != "READY=1" {
		t.Fatal("missing readiness", err)
	}
}
