package clientplugin

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func lookPathWindows(binary, home string, getenv func(string) string) (string, error) {
	dirs := []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".bun", "bin")}
	if dir := getenv("APPDATA"); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "npm"))
	}
	if dir := getenv("LOCALAPPDATA"); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "Microsoft", "WinGet", "Links"))
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		if found, err := exec.LookPath(filepath.Join(dir, binary)); err == nil {
			return found, nil
		}
	}
	return "", exec.ErrNotFound
}

func hostCLICommand(ctx context.Context, binary string, args []string) (*exec.Cmd, error) {
	ext := strings.ToLower(filepath.Ext(binary))
	if ext != ".cmd" && ext != ".bat" {
		cmd := exec.CommandContext(ctx, binary, args...) //nolint:gosec // G204: resolved CLI path and arguments for official client plugins
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return cmd, nil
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
