// Package readiness reports startup only after a listener is usable.
package readiness

import (
	"net"
	"os"
)

// Ready is a no-op outside a systemd notification service.
func Ready() error {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return nil
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte("READY=1"))
	return err
}

// Listener reports readiness on first Accept, after ServeTLS has loaded
// the certificate and finished configuring the server.
type Listener struct {
	net.Listener
	ready bool
}

func (l *Listener) Accept() (net.Conn, error) {
	if !l.ready {
		if err := Ready(); err != nil {
			return nil, err
		}
		l.ready = true
	}
	return l.Listener.Accept()
}
