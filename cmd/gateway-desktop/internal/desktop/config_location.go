package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo"
)

// nearestConfigLocation does not create a file or directory just to reveal it.
func NearestConfigLocation(path string) (string, bool, error) {
	target, err := filepath.Abs(path)
	if err != nil {
		return "", false, err
	}
	for {
		info, err := os.Stat(target)
		if err == nil {
			return target, !info.IsDir(), nil
		}
		if !os.IsNotExist(err) {
			return "", false, fmt.Errorf("%s: %w", i18n.T("app.client_config.open_failed"), err)
		}
		parent := filepath.Dir(target)
		if parent == target {
			return "", false, errors.New(i18n.T("app.client_config.not_found", path))
		}
		target = parent
	}
}

func RevealClientConfig(path string) error {
	target, file, err := NearestConfigLocation(path)
	if err != nil {
		return err
	}
	if file {
		mygo.Shell.ShowItemInFolder(target)
		return nil
	}
	return mygo.Shell.OpenPath(target)
}
