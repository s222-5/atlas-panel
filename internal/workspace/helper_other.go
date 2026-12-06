//go:build !linux

package workspace

import (
	"errors"
	"net"

	"github.com/atlas-panel/atlas/internal/ipc"
)

func RegisterHelper(_ *ipc.Server) {}

func WorkerConnection() (*net.UnixConn, error) {
	return nil, errors.New("workspace workers require Linux")
}

func restrictWorkspace(string) error {
	return errors.New("workspace file operations require Linux")
}

func renameNoReplace(string, string) error {
	return errors.New("workspace file operations require Linux")
}
