package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/api"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func TestLifecycleMultiRepoEndToEnd(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	t.Setenv("GATEWAY_AUTH_FILE", "")
	data := t.TempDir()
	g, svcs, err := gateway.New(data, "http://127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	server := httptest.NewServer(api.Handler(g, svcs))
	t.Cleanup(server.Close)

	if err := svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}
	grant := func(repoID, service, mode string) {
		t.Helper()
		_, err := svcs.Scope.SaveScopeRule(scope.ScopeRule{
			RepoKey: repoID, Grants: []scope.ServiceGrant{{ServerID: service, Access: mode}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	bind := func(name, service, mode string) (string, string) {
		t.Helper()
		if err := svcs.Registry.SaveServer(registry.Server{
			ID: service, Name: service, Kind: "http", Endpoint: server.URL, Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{"GET", "POST"} {
			tool := registry.Tool{
				ID: service + "." + strings.ToLower(method), Name: strings.ToLower(method), ServerID: service,
				Description: "Fixture tool", Enabled: true, ReadOnly: method == "GET",
				Method: method, Path: "/", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			}
			if err := svcs.Registry.SaveTool(tool); err != nil {
				t.Fatal(err)
			}
		}
		cwd := filepath.Join(t.TempDir(), name)
		initTestRepo(t, cwd)
		repo, err := svcs.Scope.SaveRepository(t.Context(), scope.SaveRepositoryRequest{Name: name, Path: cwd})
		if err != nil {
			t.Fatal(err)
		}
		grant(repo.ID, service, mode)
		return cwd, repo.ID
	}
	repoA, idA := bind("repoA", "logs", "ro")
	repoB, _ := bind("repoB", "issues", "rw")

	// A new hook process handles every event, as it would in the host.
	bin := filepath.Join(t.TempDir(), "gateway-hook.exe")
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags=-X github.com/DengNaichen/mcp-gateway/internal/buildinfo.channel="+buildinfo.Current().Channel, "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build hook: %v\n%s", err, out)
	}
	call := func(cwd, event string) string {
		t.Helper()
		input, _ := json.Marshal(map[string]string{"cwd": cwd, "hook_event_name": event, "session_id": "session-" + filepath.Base(cwd)})
		cmd := exec.CommandContext(t.Context(), bin, "claude", "--data", data, "--url", server.URL, "--event", event)
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", filepath.Base(cwd), event, err, out)
		}
		return string(out)
	}
	check := func(cwd, event, heading, serviceLine string) {
		t.Helper()
		raw := call(cwd, event)
		var response struct {
			Output struct {
				Event string `json:"hookEventName"`
				Text  string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(raw), &response); err != nil || response.Output.Event != event {
			t.Fatalf("%s: invalid response %q (%v)", event, raw, err)
		}
		lines := strings.Split(response.Output.Text, "\n")
		if len(lines) != 3 || !slices.Equal(lines[:2], []string{heading, serviceLine}) || !strings.Contains(lines[2], "`discover_tools`") {
			t.Fatalf("%s: unexpected scope or service list:\n%s", event, response.Output.Text)
		}
	}
	const start, prompt = "SessionStart", "UserPromptSubmit"
	check(repoA, start, "Available MCP Gateway services for this repository (repoA):", "- logs (ro): logs")
	check(repoB, start, "Available MCP Gateway services for this repository (repoB):", "- issues (rw): issues")
	if got := call(repoA, prompt); got != "" {
		t.Fatalf("duplicate context on first prompt: %q", got)
	}
	grant(idA, "logs", "rw")
	check(repoA, prompt, "MCP Gateway services for this repository (repoA) have been updated:", "- logs (rw): logs")
	if got := call(repoA, prompt); got != "" {
		t.Fatalf("duplicate context after update: %q", got)
	}
	server.Close()
	for _, event := range []string{start, prompt} {
		if got := call(repoA, event); got != "" {
			t.Fatalf("offline %s: %q", event, got)
		}
	}
}
