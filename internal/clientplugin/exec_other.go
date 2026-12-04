//go:build !windows

package clientplugin

import (
	"context"
	"os/exec"
)

func lookPathWindows(_, _ string, _ func(string) string) (string, error) {
	return "", exec.ErrNotFound
}

func hostCLICommand(ctx context.Context, binary string, args []string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, binary, args...), nil //nolint:gosec // G204: resolved CLI path and arguments for official client plugins
}
