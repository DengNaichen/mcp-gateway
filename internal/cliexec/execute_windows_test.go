package cliexec

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

const fakeWindowsGH = `package main
import ("fmt"; "os"; "path/filepath"; "strings")
func main() {
    cwd, err := os.Getwd()
    if err != nil || os.Getenv("USERPROFILE") != cwd ||
        os.Getenv("GH_CONFIG_DIR") != filepath.Join(cwd, "gh") ||
        os.Getenv("APPDATA") != filepath.Join(cwd, "config") ||
        os.Getenv("TEMP") != filepath.Join(cwd, "tmp") ||
        !filepath.IsAbs(os.Getenv("SYSTEMROOT")) ||
        os.Getenv("MCP_GATEWAY_HOST_ONLY") != "" ||
        filepath.Base(os.Args[0]) != "gh.exe" ||
        strings.Join(os.Args[1:], "|") != "issue|comment|-R=owner/repo|--body=literal & %PATH%|--|1" {
        os.Exit(3)
    }
    fmt.Println(os.Getenv("GH_TOKEN"))
}
`

func TestWindowsControlledGH(t *testing.T) {
	dir := t.TempDir()
	// Specify the owner even when this test runs in an elevated Windows CI job.
	data, err := createRunDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "fake.go")
	bin := filepath.Join(dir, "GitHub CLI.exe")
	if err := os.WriteFile(src, []byte(fakeWindowsGH), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v %s", err, out)
	}
	pinned, err := Pin(registry.Server{Kind: "cli", Command: bin, Env: map[string]string{"GH_TOKEN": "$" + "{GH_TOKEN}"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	root, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(platformEnvironment(data, "config", "tmp"), "SYSTEMROOT="+root) {
		t.Fatal("SYSTEMROOT must be set explicitly in the isolated environment")
	}
	t.Setenv("MCP_GATEWAY_HOST_ONLY", "host-only")
	out, err := Run(t.Context(), data, pinned, "issue.comment", map[string]any{"number": 1, "repo": "owner/repo", "body": "literal & %PATH%"}, "test-token", nil)
	if err != nil || out.(map[string]any)["output"] != "[redacted]" {
		t.Fatalf("run controlled Windows CLI: %v %v", out, err)
	}
	if entries, err := os.ReadDir(data); err != nil || len(entries) != 0 {
		t.Fatalf("staging directory was not cleaned: %v %v", entries, err)
	}
}
