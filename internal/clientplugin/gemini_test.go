package clientplugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func TestGeminiSetupCommandUsesBundledCLI(t *testing.T) {
	home := t.TempDir()
	bundled := workspace.BundledCLIPath(home)
	if err := os.MkdirAll(filepath.Dir(bundled), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundled, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := geminiSetupCommand("http://127.0.0.1:8788/mcp", home, func(string) (string, error) {
		return "/opt/homebrew/bin/mgw", nil
	})
	want := workspace.ShellQuote(bundled) + " mcp-stdio -url 'http://127.0.0.1:8788/mcp?agent=gemini'"
	if got != want {
		t.Fatalf("geminiSetupCommand() =\n  %s\nwant:\n  %s", got, want)
	}
}

func TestGeminiSetupCommandFallsBackToLocalBinAndLookPath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "my home")
	got := geminiSetupCommand("http://127.0.0.1:8788", home, func(string) (string, error) {
		return "", errors.New("not found")
	})
	wantBin := workspace.ShellQuote(workspace.BundledCLIPath(home))
	want := wantBin + " mcp-stdio -url 'http://127.0.0.1:8788/mcp?agent=gemini'"
	if got != want {
		t.Fatalf("fallback command = %q, want %q", got, want)
	}
	if !strings.HasPrefix(got, "'") {
		t.Errorf("expected path with space to be shell-quoted: %q", got)
	}

	if invalid := geminiSetupCommand("not-a-url", home, nil); invalid != "" {
		t.Errorf("invalid endpoint returned %q, want empty", invalid)
	}
}
