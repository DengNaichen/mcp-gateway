package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsParentProcessName(t *testing.T) {
	const key = "MGW_TEST_EXPECTED_PARENT"
	if want := os.Getenv(key); want != "" {
		if got := currentParentProcessName(); !strings.EqualFold(got, want) {
			t.Fatalf("parent process name = %q, want %q", got, want)
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestWindowsParentProcessName$")
	cmd.Env = append(os.Environ(), key+"="+filepath.Base(exe))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child process: %v\n%s", err, out)
	}
}
