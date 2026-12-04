//go:build !windows

package workspace

import (
	"errors"
	"os"
)

func createScopeKeyFile(path string, key []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) //nolint:gosec // local instance data
	if err != nil {
		return err
	}
	if _, err = f.Write(key); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
		return err
	}
	return os.Chmod(path, 0600)
}

func readScopeKeyFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("scope.key is not a regular file")
	}
	raw, err := os.ReadFile(path) //nolint:gosec // local instance data
	if err == nil && len(raw) == ScopeKeyLength && info.Mode().Perm() != 0600 {
		_ = os.Chmod(path, 0600)
	}
	return raw, err
}
