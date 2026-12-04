//go:build !windows

package procutil

import (
	"context"
	"os/exec"
)

func Start(cmd *exec.Cmd) (stop func(), err error) {
	ConfigureProcess(cmd)
	return func() {}, cmd.Start()
}

func CommandContext(ctx context.Context, command string, args ...string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, command, args...), nil //nolint:gosec // G204: callers provide authorized executable paths and arguments
}
