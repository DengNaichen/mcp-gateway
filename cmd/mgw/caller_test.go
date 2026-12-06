package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func clearCallerEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID",
		"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT",
		"CODEX_SESSION_ID", "CODEX_THREAD_ID", "CURSOR_AGENT",
	} {
		t.Setenv(key, "")
	}
}

func TestDetectCallerIdentity(t *testing.T) {
	longSID := strings.Repeat("a", workspace.MaxHostIDLength+20)
	cases := []struct {
		name   string
		env    []string
		parent string
		want   callerIdentity
	}{
		{
			name: "antigravity env with conversation id",
			env:  []string{"ANTIGRAVITY_AGENT=1", "ANTIGRAVITY_CONVERSATION_ID=conv-42"},
			want: callerIdentity{Agent: "antigravity", SID: "conv-42"},
		},
		{
			name: "antigravity env bounds conversation id length",
			env:  []string{"ANTIGRAVITY_AGENT=true", "ANTIGRAVITY_CONVERSATION_ID=" + longSID},
			want: callerIdentity{Agent: "antigravity", SID: longSID[:workspace.MaxHostIDLength]},
		},
		{
			name:   "antigravity parent process fallback",
			env:    []string{"ANTIGRAVITY_CONVERSATION_ID=conv-parent"},
			parent: "/Users/dev/.antigravity/antigravity/bin/agy",
			want:   callerIdentity{Agent: "antigravity", SID: "conv-parent"},
		},
		{
			name:   "antigravity parent process bare name",
			parent: "agy",
			want:   callerIdentity{Agent: "antigravity"},
		},
		{
			name: "claude via CLAUDECODE",
			env:  []string{"CLAUDECODE=1"},
			want: callerIdentity{Agent: "claude"},
		},
		{
			name: "claude via CLI entrypoint",
			env:  []string{"CLAUDE_CODE_ENTRYPOINT=cli"},
			want: callerIdentity{Agent: "claude"},
		},
		{
			name: "codex session id takes precedence over thread id",
			env:  []string{"CODEX_SESSION_ID=codex-session", "CODEX_THREAD_ID=codex-thread"},
			want: callerIdentity{Agent: "codex", SID: "codex-session"},
		},
		{
			name: "codex thread id fallback",
			env:  []string{"CODEX_THREAD_ID=codex-thread"},
			want: callerIdentity{Agent: "codex", SID: "codex-thread"},
		},
		{
			name: "cursor via CURSOR_AGENT",
			env:  []string{"CURSOR_AGENT=1"},
			want: callerIdentity{Agent: "cursor"},
		},
		{
			name:   "empty agent env values fall back to gatewayctl",
			env:    []string{"ANTIGRAVITY_AGENT=", "CLAUDECODE=  ", "CODEX_THREAD_ID=", "CURSOR_AGENT="},
			parent: "-zsh",
			want:   callerIdentity{Agent: "gatewayctl"},
		},
		{
			name:   "human shell falls back to gatewayctl",
			env:    []string{"SHELL=/bin/zsh", "TERM=xterm-256color"},
			parent: "/bin/zsh",
			want:   callerIdentity{Agent: "gatewayctl"},
		},
		{
			name:   "host configuration does not identify the caller",
			env:    []string{"CODEX_HOME=/tmp/config", "CURSOR_TRACE_ID=trace", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"},
			parent: "/bin/zsh",
			want:   callerIdentity{Agent: "gatewayctl"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectCallerIdentity(tc.env, func() string { return tc.parent })
			if got != tc.want {
				t.Fatalf("detectCallerIdentity() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestResolveCallerIdentityOverride(t *testing.T) {
	env := []string{"ANTIGRAVITY_AGENT=1", "ANTIGRAVITY_CONVERSATION_ID=conv-99"}
	noParent := func() string { return "" }

	if got := resolveCallerIdentityWith("", env, noParent); got != (callerIdentity{Agent: "antigravity", SID: "conv-99"}) {
		t.Fatalf("auto-detect = %+v, want antigravity with sid", got)
	}
	if got := resolveCallerIdentityWith("gatewayctl", env, noParent); got != (callerIdentity{Agent: "gatewayctl"}) {
		t.Fatalf("explicit gatewayctl override = %+v, want gatewayctl without sid", got)
	}
	if got := resolveCallerIdentityWith("claude", env, noParent); got != (callerIdentity{Agent: "claude"}) {
		t.Fatalf("explicit claude override = %+v, want claude without sid", got)
	}
	if got := resolveCallerIdentityWith("antigravity", env, noParent); got != (callerIdentity{Agent: "antigravity", SID: "conv-99"}) {
		t.Fatalf("explicit matching antigravity = %+v, want antigravity with sid", got)
	}
}

func TestAgentAutoDetectionAndOverrideInCommands(t *testing.T) {
	clearCallerEnvironment(t)
	dataDir := t.TempDir()
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), dataDir)
	t.Setenv("ANTIGRAVITY_AGENT", "1")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "agy-conv-216")

	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	type expectation struct {
		wantPath  string
		wantOp    string
		wantAgent string
		wantSID   string
		checkURL  bool
	}
	var current expectation
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != current.wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, current.wantPath)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if current.checkURL {
			if got := r.URL.Query().Get("agent"); got != current.wantAgent {
				t.Errorf("query agent = %q, want %q", got, current.wantAgent)
			}
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		hash, _, _, err := workspace.CanonicalArgsHashJSON(raw, workspace.CurrentContextField())
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		claims, err := workspace.VerifyToken(key, r.Header.Get("X-Gateway-Scope"), workspace.VerifyParams{
			Channel:    buildinfo.Current().Channel,
			URLAgent:   current.wantAgent,
			AllowedOps: []string{current.wantOp},
			ArgsHash:   hash,
		}, time.Now())
		if err != nil {
			t.Errorf("VerifyToken(%s): %v", current.wantOp, err)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if claims.SID != current.wantSID {
			t.Errorf("claims.SID = %q, want %q", claims.SID, current.wantSID)
		}
		w.Header().Set("Content-Type", "application/json")
		if current.wantOp == "cli_exec" {
			_ = json.NewEncoder(w).Encode(apitypes.InvokeResult{Protocol: "cli", ToolID: "gh.pr.view", Data: map[string]any{"ok": true}})
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer host.Close()

	for _, tc := range []struct {
		name  string
		args  []string
		want  expectation
		codex bool
	}{
		{
			name: "search auto-detects antigravity and sid",
			args: []string{"search", "list", "issues"},
			want: expectation{wantPath: "/api/discover", wantOp: "discover_tools", wantAgent: "antigravity", wantSID: "agy-conv-216", checkURL: true},
		},
		{
			name: "call auto-detects antigravity and sid",
			args: []string{"-args", `{"q":"ok"}`, "call", "svc.ping"},
			want: expectation{wantPath: "/api/invoke", wantOp: "invoke_tool", wantAgent: "antigravity", wantSID: "agy-conv-216", checkURL: true},
		},
		{
			name: "exec auto-detects antigravity and sid",
			args: []string{"exec", "--", "pr", "view", "1"},
			want: expectation{wantPath: "/api/cli/exec", wantOp: "cli_exec", wantAgent: "antigravity", wantSID: "agy-conv-216"},
		},
		{
			name:  "call signs the codex session id",
			args:  []string{"-args", `{"q":"ok"}`, "call", "svc.ping"},
			want:  expectation{wantPath: "/api/invoke", wantOp: "invoke_tool", wantAgent: "codex", wantSID: "codex-session", checkURL: true},
			codex: true,
		},
		{
			name:  "exec signs the codex session id",
			args:  []string{"exec", "--", "pr", "view", "1"},
			want:  expectation{wantPath: "/api/cli/exec", wantOp: "cli_exec", wantAgent: "codex", wantSID: "codex-session"},
			codex: true,
		},
		{
			name: "global -agent overrides auto-detection",
			args: []string{"-agent", "claude", "search", "list", "issues"},
			want: expectation{wantPath: "/api/discover", wantOp: "discover_tools", wantAgent: "claude", wantSID: "", checkURL: true},
		},
		{
			name: "exec -agent overrides auto-detection",
			args: []string{"exec", "-agent", "gatewayctl", "--", "pr", "view", "1"},
			want: expectation{wantPath: "/api/cli/exec", wantOp: "cli_exec", wantAgent: "gatewayctl", wantSID: ""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.codex {
				t.Setenv("ANTIGRAVITY_AGENT", "")
				t.Setenv("CODEX_SESSION_ID", "codex-session")
			}
			current = tc.want
			var out bytes.Buffer
			if err := runWithArgs(append([]string{"-url", host.URL}, tc.args...), &out); err != nil {
				t.Fatalf("runWithArgs(%v) failed: %v", tc.args, err)
			}
		})
	}
}
