package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func TestGatewayctlExecSubprocess(t *testing.T) {
	args := os.Getenv("GATEWAYCTL_EXEC_TEST_ARGS")
	if args == "" {
		return
	}
	var argv []string
	if err := json.Unmarshal([]byte(args), &argv); err != nil {
		t.Fatal(err)
	}
	os.Args = append([]string{commandName()}, argv...)
	main()
	os.Exit(0)
}

func TestGatewayctlExecScopeAndApprovalExit(t *testing.T) {
	clearCallerEnvironment(t)
	dataDir := t.TempDir()
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), dataDir)
	t.Setenv("GATEWAY_TOKEN", "test-gateway-token")
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	expectedArgv := []string{"pr", "merge", "1", "-R=owner/repo", "--squash"}
	var calls atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/cli/exec" || r.Method != "POST" {
			t.Errorf("wrong exec request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		var in apitypes.CLIExecRequest
		if err := json.Unmarshal(raw, &in); err != nil || in.ServiceID != "gh" || in.SkillID != "release" || !slices.Equal(in.Argv, expectedArgv) {
			t.Errorf("incorrect exec body: %s (%v)", raw, err)
			w.WriteHeader(400)
			return
		}
		token := r.Header.Get("X-Gateway-Scope")
		hash, _, _, err := workspace.CanonicalArgsHashJSON(raw, workspace.CurrentContextField())
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if _, err := workspace.VerifyToken(key, token, workspace.VerifyParams{
			Channel: buildinfo.Current().Channel, URLAgent: "gatewayctl", AllowedOps: []string{"cli_exec"}, ArgsHash: hash,
		}, time.Now()); err != nil {
			t.Errorf("token did not bind the sent body: %v", err)
			w.WriteHeader(400)
			return
		}
		if in.ApprovalID != "" && in.ApprovalID != "apv_test" {
			t.Errorf("wrong approval ID: %q", in.ApprovalID)
			w.WriteHeader(400)
			return
		}
		status := "approval_required"
		if in.ApprovalID != "" {
			status = "approval_pending"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(202)
		if err := json.NewEncoder(w).Encode(apitypes.InvokeResult{
			Status: status, Protocol: "cli", Approval: &apitypes.ApprovalChallenge{ApprovalID: "apv_test"},
		}); err != nil {
			t.Error(err)
		}
	}))
	defer host.Close()

	for _, status := range []string{"approval_required", "approval_pending"} {
		args := []string{"-url", host.URL, "exec", "-skill", "release"}
		if status == "approval_pending" {
			args = append(args, "-approval", "apv_test")
		}
		args = append(append(args, "--"), expectedArgv...)
		out, stderr, code := execGatewayctl(t, args)
		var challenge struct {
			Status       string `json:"status"`
			ApprovalID   string `json:"approval_id"`
			RetryCommand string `json:"retry_command"`
		}
		if err := json.Unmarshal(out, &challenge); err != nil || code != 75 || stderr != "" ||
			challenge.Status != status || challenge.ApprovalID != "apv_test" || !strings.Contains(challenge.RetryCommand, "-approval=apv_test") {
			t.Fatalf("challenge exit=%d stdout=%s stderr=%s err=%v", code, out, stderr, err)
		}
	}
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), t.TempDir())
	_, stderr, code := execGatewayctl(t, append([]string{"-url", host.URL, "exec", "-skill", "release", "--"}, expectedArgv...))
	if code != 1 || !strings.Contains(stderr, "could not read scope.key") || calls.Load() != 2 {
		t.Fatalf("missing scope key: exit=%d stderr=%q requests=%d", code, stderr, calls.Load())
	}
}

func TestGatewayctlExecScopeOff(t *testing.T) {
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), t.TempDir())
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Gateway-Scope") != "" {
			t.Error("scope off request carried a signature")
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(apitypes.InvokeResult{Protocol: "cli", ToolID: "other.repo.view", Data: map[string]string{"name": "owner/repo"}}); err != nil {
			t.Error(err)
		}
	}))
	defer host.Close()
	out, stderr, code := execGatewayctl(t, []string{"-url", host.URL, "exec", "-scope", "off", "-service", "other", "repo", "view", "owner/repo"})
	if code != 0 || stderr != "" || !bytes.Contains(out, []byte("other.repo.view")) {
		t.Fatalf("scope off: exit=%d stdout=%s stderr=%q", code, out, stderr)
	}
}

func TestGatewayctlRESTCommandsSignScope(t *testing.T) {
	clearCallerEnvironment(t)
	dataDir := t.TempDir()
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), dataDir)
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	type check struct {
		args    []string
		wantOp  string
		toolID  string
		hasBody bool
	}
	cases := []check{
		{args: []string{"list"}, wantOp: "catalog"},
		{args: []string{"search", "list", "issues"}, wantOp: "discover_tools", hasBody: true},
		{args: []string{"schema", "svc.ping"}, wantOp: "get_tool_schema", toolID: "svc.ping"},
		{args: []string{"-args", `{"q":"ok"}`, "call", "svc.ping"}, wantOp: "invoke_tool", hasBody: true},
	}
	var current check
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		var wantHash string
		ctxField := workspace.CurrentContextField()
		switch {
		case current.hasBody:
			wantHash, _, _, err = workspace.CanonicalArgsHashJSON(raw, ctxField)
		case current.toolID != "":
			wantHash, err = argbind.CanonicalArgsHash(map[string]any{"tool_id": current.toolID}, ctxField)
		default:
			wantHash, err = argbind.CanonicalArgsHash(nil, ctxField)
		}
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		token := r.Header.Get("X-Gateway-Scope")
		if _, err := workspace.VerifyToken(key, token, workspace.VerifyParams{
			Channel: buildinfo.Current().Channel, URLAgent: "gatewayctl", AllowedOps: []string{current.wantOp}, ArgsHash: wantHash,
		}, time.Now()); err != nil {
			t.Errorf("%s invalid scope token: %v", current.wantOp, err)
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer host.Close()

	for _, tc := range cases {
		current = tc
		var out bytes.Buffer
		if err := runWithArgs(append([]string{"-url", host.URL}, tc.args...), &out); err != nil {
			t.Fatalf("%v failed: %v", tc.args, err)
		}
	}

	unsignedHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Gateway-Scope"); got != "" {
			t.Errorf("expected unsigned request, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer unsignedHost.Close()

	var out bytes.Buffer
	if err := runWithArgs([]string{"-url", unsignedHost.URL, "-scope", "off", "list"}, &out); err != nil {
		t.Fatalf("-scope off list failed: %v", err)
	}
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), t.TempDir())
	out.Reset()
	if err := runWithArgs([]string{"-url", unsignedHost.URL, "list"}, &out); err != nil {
		t.Fatalf("missing scope.key fallback failed: %v", err)
	}
}

func mgwSubprocess(t *testing.T, ctx context.Context, args []string) *exec.Cmd {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestGatewayctlExecSubprocess$")
	cmd.Env = append(os.Environ(), "GATEWAYCTL_EXEC_TEST_ARGS="+string(raw))
	return cmd
}

func execGatewayctl(t *testing.T, args []string) ([]byte, string, int) {
	t.Helper()
	cmd := mgwSubprocess(t, t.Context(), args)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, stderr.String(), 0
	}
	var e *exec.ExitError
	if errors.As(err, &e) {
		return out, stderr.String(), e.ExitCode()
	}
	t.Fatal(err)
	return nil, "", -1
}
