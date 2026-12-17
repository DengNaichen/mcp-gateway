package upstream

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the same MCP lifecycle through a batch launcher, as used by npx.
func TestWindowsStdioCommandShim(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(t.TempDir(), "MCP fixture.cmd")
	script := "@echo off\r\n\"" + strings.ReplaceAll(exe, "%", "%%") + "\" %*\r\n"
	if err := os.WriteFile(shim, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	testStdioSession(t, shim)
}
