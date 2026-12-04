package procutil

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func CommandContext(ctx context.Context, binary string, args ...string) (*exec.Cmd, error) {
	original := exec.CommandContext(ctx, binary, args...) //nolint:gosec // G204: callers provide authorized local commands
	if original.Err != nil {
		return nil, original.Err
	}
	binary = original.Path
	ext := strings.ToLower(filepath.Ext(binary))
	if ext != ".cmd" && ext != ".bat" {
		original.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return original, nil
	}
	sysdir, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(sysdir, "cmd.exe")) //nolint:gosec // system executable used to run installed Windows command shims
	// Expand each literal once inside a quoted argument. /V:OFF prevents
	// delayed expansion from interpreting exclamation marks in local paths.
	var line strings.Builder
	line.WriteString(`cmd.exe /D /V:OFF /S /C "`)
	for i, value := range append([]string{binary}, args...) {
		if strings.ContainsAny(value, "\"\r\n\x00") {
			return nil, fmt.Errorf("argument %d cannot be passed to a Windows command shim", i)
		}
		if i > 0 {
			line.WriteByte(' ')
		}
		key := fmt.Sprintf("MCP_GATEWAY_CLI_ARG_%d", i)
		cmd.Env = append(cmd.Env, key+"="+value)
		line.WriteString(`"%` + key + `%"`)
	}
	line.WriteByte('"')
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: line.String()}
	return cmd, nil
}
