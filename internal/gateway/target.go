package gateway

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// resolveCommand returns the executable a command name starts, as
// exec.Command would find it, so a new spelling of the same program is not a
// new target. A command that cannot be resolved is compared as written.
func resolveCommand(command, workDir string) string {
	if command == "" {
		return ""
	}
	path := command
	switch {
	case filepath.IsAbs(path):
	case !strings.ContainsRune(path, filepath.Separator):
		found, err := exec.LookPath(path)
		if err != nil {
			return command
		}
		path = found
	default:
		base := workDir
		if base == "" {
			var err error
			if base, err = os.Getwd(); err != nil {
				return command
			}
		}
		path = filepath.Join(base, path)
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return path
}
