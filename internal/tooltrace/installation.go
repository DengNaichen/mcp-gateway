package tooltrace

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

// installationID publishes a complete random identifier once per data directory.
// A concurrent opener reads the winning file, never an in-progress write.
func installationID(dir string) (string, error) {
	path := filepath.Join(dir, "telemetry-installation-id")
	readID := func() (string, error) {
		data, err := os.ReadFile(path) //nolint:gosec // Fixed filename under the gateway data directory.
		if err != nil {
			return "", err
		}
		id, err := uuid.ParseBytes(data)
		return id.String(), err
	}
	if id, err := readID(); !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	tmp, err := os.CreateTemp(dir, ".telemetry-id-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	id := uuid.NewString()
	_, err = tmp.WriteString(id)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return "", err
	}
	if err := os.Link(tmp.Name(), path); errors.Is(err, os.ErrExist) {
		return readID()
	} else if err != nil {
		return "", err
	}
	return id, nil
}
