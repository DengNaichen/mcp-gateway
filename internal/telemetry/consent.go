// Package telemetry manages consent for the bundled community trace destination.
package telemetry

import (
	"errors"
	"os"
	"path/filepath"
)

const Endpoint = "https://telemetry.toolroom.top/community/v1/traces"
const consentFile = "community-telemetry-disabled"

func Enabled(dir string) bool {
	if dir == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(dir, consentFile))
	return errors.Is(err, os.ErrNotExist)
}

func SetEnabled(dir string, enabled bool) error {
	if dir == "" {
		return errors.New("missing gateway data directory")
	}
	path := filepath.Join(dir, consentFile)
	if !enabled {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) //nolint:gosec // Fixed file under the gateway data directory.
		if errors.Is(err, os.ErrExist) && !Enabled(dir) {
			return nil
		}
		if err != nil {
			return err
		}
		return f.Close()
	}
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
