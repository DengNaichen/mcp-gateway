package clientplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/procutil"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func TestWindowsCommandShim(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "工具 & test")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "fake cli.cmd")
	if err := os.WriteFile(shim, []byte("@echo off\r\nset \"Received=%~1\"\r\nset Received\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const arg = "quoted & literal %PATH% ! text"
	cmd, err := procutil.CommandContext(t.Context(), shim, arg)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), cmd.Env...)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "Received="+arg {
		t.Fatalf("shim output %q: %v", out, err)
	}
}

func TestWindowsInstalledHookSignsInput(t *testing.T) {
	home := filepath.Join(t.TempDir(), "工具 & O’Brien")
	dataDir := filepath.Join(home, "gateway data")
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(home, "gateway-hook.exe")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", hook,
		"-ldflags=-X github.com/DengNaichen/mcp-gateway/internal/buildinfo.channel="+buildinfo.Current().Channel, "../../cmd/gateway-hook")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Hook: %v\n%s", err, out)
	}
	m := New(Options{HomeDir: home, DataDir: dataDir, BinPath: hook, Runner: &fakeRunner{home: home}})
	if err := m.Install(ClientCursor, "http://127.0.0.1:8788/mcp"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(m.cursorPluginDir(), "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Hooks map[string][]struct{ Command string }
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	name, argString, _ := strings.Cut(config.Hooks["preToolUse"][0].Command, " ")
	repo := t.TempDir()
	event := `{"hook_event_name":"preToolUse","tool_name":"MCP:discover_tools","workspace_roots":[` + mustJSON(repo) + `],"tool_input":{"intent":"检查日志"}}`
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, strings.Fields(argString)...)
	cmd.Env = append(os.Environ(), "GATEWAY_HOOK_BIN=")
	cmd.Stdin = strings.NewReader(event)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("Hook: %v\nstdout: %s\nstderr: %s", err, out, stderr.String())
	}
	var result struct {
		Input map[string]any `json:"updated_input"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("Hook output %q: %v", out, err)
	}
	field := workspace.CurrentContextField()
	token, _ := result.Input[field].(string)
	hash, err := argbind.CanonicalArgsHash(result.Input, field)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := workspace.VerifyToken(key, token, workspace.VerifyParams{
		Channel: buildinfo.Current().Channel, URLAgent: "cursor", AllowedOps: []string{"discover_tools"}, ArgsHash: hash,
	}, time.Now())
	if err != nil || !workspace.SameFilePath(repo, claims.Cwd) || result.Input["intent"] != "检查日志" {
		direct := exec.CommandContext(ctx, hook, "cursor", "--data", dataDir)
		direct.Stdin = strings.NewReader(event)
		baseline, baselineErr := direct.CombinedOutput()
		t.Fatalf("Hook did not sign the input: %v; stderr %q; direct Hook signed=%t, err=%v",
			err, stderr.String(), bytes.Contains(baseline, []byte(field)), baselineErr)
	}
}
