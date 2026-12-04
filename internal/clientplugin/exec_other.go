//go:build !windows

package clientplugin

import "os/exec"

func lookPathWindows(_, _ string, _ func(string) string) (string, error) {
	return "", exec.ErrNotFound
}
