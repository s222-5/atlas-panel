//go:build !linux && !darwin

package filemanager

import "errors"

func RenameNoReplace(string, string) error {
	return errors.New("atomic no-replace rename requires Linux or macOS")
}
