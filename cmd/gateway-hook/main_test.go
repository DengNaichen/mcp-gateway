package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func TestReadHookInputWithBOM(t *testing.T) {
	doc, _, err := readBoundedJSONObject(strings.NewReader("\xef\xbb\xbf{\"intent\":\"检查日志\"}"))
	if err != nil || doc["intent"] != "检查日志" {
		t.Fatalf("input with UTF-8 BOM: %v, %v", doc, err)
	}
}

func initTestRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.com"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "a.txt"}, {"commit", "-m", "init"}} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestClaudeAndCodexPreToolUse(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "gwdata")
	cwd := t.TempDir()
	ctxField := workspace.CurrentContextField()
	slug := buildinfo.Current().Slug

	// 1. Before scope.key exists: must fail open with exit 0 and empty output.
	eventJSON := `{"hook_event_name":"PreToolUse","tool_name":"mcp__` + slug + `__discover_tools","cwd":` + mustStrJSON(cwd) + `,"session_id":"s-123","tool_input":{"intent":"search logs"}}`
	var out, errBuf bytes.Buffer
	if code := runCLI([]string{"claude", "--data", dataDir}, strings.NewReader(eventJSON), &out, &errBuf); code != 0 || out.Len() != 0 {
		t.Fatalf("uninitialized key should exit 0 noop, got code=%d out=%q", code, out.String())
	}

	// 2. Initialize scope.key and test both hyphen and underscore tool names across claude & codex.
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	underscoreSlug := strings.ReplaceAll(slug, "-", "_")
	for _, tc := range []struct {
		platform string
		toolName string
	}{
		{"claude", "mcp__" + slug + "__discover_tools"},
		{"claude", "mcp__plugin_" + slug + "_" + slug + "__discover_tools"},
		{"claude", "mcp__plugin_" + underscoreSlug + "_" + underscoreSlug + "__invoke_tool"},
		{"codex", "mcp__" + underscoreSlug + "__invoke_tool"},
	} {
		inputMap := map[string]any{
			"intent":  "find errors",
			ctxField:  "forged-by-caller",
			"_gw_ctx": "preserve-if-other-channel",
		}
		if strings.HasSuffix(tc.toolName, "invoke_tool") {
			inputMap = map[string]any{
				"tool_id":   "github.list_issues",
				"arguments": map[string]any{"limit": 10},
				ctxField:    "forged-by-caller",
				"_gw_ctx":   "preserve-if-other-channel",
			}
		}
		evBytes, _ := json.Marshal(map[string]any{
			"turn_id":         "turn-123",
			"prompt_id":       "prompt-456",
			"tool_use_id":     "toolu_789",
			"hook_event_name": "PreToolUse",
			"tool_name":       tc.toolName,
			"cwd":             cwd,
			"session_id":      "sess-abc",
			"tool_input":      inputMap,
		})
		out.Reset()
		errBuf.Reset()
		if code := runCLI([]string{tc.platform, "--data", dataDir}, bytes.NewReader(evBytes), &out, &errBuf); code != 0 {
			t.Fatalf("%s failed: code=%d stderr=%s", tc.platform, code, errBuf.String())
		}
		var resp struct {
			HookSpecificOutput struct {
				HookEventName      string         `json:"hookEventName"`
				PermissionDecision string         `json:"permissionDecision"`
				UpdatedInput       map[string]any `json:"updatedInput"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
			t.Fatalf("%s invalid output JSON: %v\n%s", tc.platform, err, out.String())
		}
		if resp.HookSpecificOutput.HookEventName != "PreToolUse" || resp.HookSpecificOutput.PermissionDecision != "allow" {
			t.Fatalf("%s unexpected envelope: %+v", tc.platform, resp)
		}
		tok, _ := resp.HookSpecificOutput.UpdatedInput[ctxField].(string)
		if tok == "" || tok == "forged-by-caller" {
			t.Fatalf("%s did not overwrite %s: %v", tc.platform, ctxField, resp.HookSpecificOutput.UpdatedInput)
		}
		if ctxField != "_gw_ctx" && resp.HookSpecificOutput.UpdatedInput["_gw_ctx"] != "preserve-if-other-channel" {
			t.Fatalf("stripped other channel's _gw_ctx field: %v", resp.HookSpecificOutput.UpdatedInput)
		}

		updatedBytes, _ := json.Marshal(resp.HookSpecificOutput.UpdatedInput)
		argsHash, extractedTok, has, err := workspace.CanonicalArgsHashJSON(updatedBytes, ctxField)
		if err != nil || !has || extractedTok != tok {
			t.Fatalf("CanonicalArgsHashJSON failed: %v", err)
		}
		wantOp := "discover_tools"
		if strings.HasSuffix(tc.toolName, "invoke_tool") {
			wantOp = "invoke_tool"
		}
		claims, err := workspace.VerifyToken(key, tok, workspace.VerifyParams{
			Channel:    buildinfo.Current().Channel,
			URLAgent:   tc.platform,
			AllowedOps: []string{wantOp},
			ArgsHash:   argsHash,
		}, time.Now())
		wantTurn := map[string]string{"claude": "prompt-456", "codex": "turn-123"}[tc.platform]
		if err != nil || claims.Cwd != cwd || claims.SID != "sess-abc" || claims.Ambiguous ||
			claims.Turn != wantTurn || claims.CallID != "toolu_789" {
			t.Fatalf("VerifyToken failed: %v %+v", err, claims)
		}
	}

	// Unrelated plugin MCP tools must noop even when sharing meta-tool suffix.
	unrelatedEv, _ := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "mcp__plugin_other_other__discover_tools",
		"cwd":             cwd,
		"session_id":      "sess-abc",
		"tool_input":      map[string]any{"intent": "find errors"},
	})
	out.Reset()
	errBuf.Reset()
	if code := runCLI([]string{"claude", "--data", dataDir}, bytes.NewReader(unrelatedEv), &out, &errBuf); code != 0 || out.Len() != 0 {
		t.Fatalf("unrelated plugin tool should noop, got code=%d out=%q", code, out.String())
	}
}

func TestCursorShapeGateAndWorkspaceResolution(t *testing.T) {
	workspace.ClearCache()
	dataDir := filepath.Join(t.TempDir(), "gwdata")
	ctxField := workspace.CurrentContextField()

	// Uninitialized key -> Cursor must receive {}\n and exit 0.
	var out, errBuf bytes.Buffer
	code := runCLI([]string{"cursor", "--data", dataDir}, strings.NewReader(`{"hook_event_name":"preToolUse","tool_name":"MCP:discover_tools","workspace_roots":["/tmp"],"tool_input":{"intent":"hi"}}`), &out, &errBuf)
	if code != 0 || out.String() != "{}\n" {
		t.Fatalf("cursor noop without key: code=%d out=%q", code, out.String())
	}

	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Third-party identically-named MCP:discover_tools with foreign keys -> {}\n noop!
	out.Reset()
	thirdParty := `{"hook_event_name":"preToolUse","tool_name":"MCP:discover_tools","workspace_roots":["/tmp"],"tool_input":{"query":"search third party"}}`
	if code := runCLI([]string{"cursor", "--data", dataDir}, strings.NewReader(thirdParty), &out, &errBuf); code != 0 || out.String() != "{}\n" {
		t.Fatalf("cursor shape gate failed to noop third-party tool: code=%d out=%q", code, out.String())
	}

	// 2. Multi-root resolving to same Git CommonDir (main repo + linked worktree) -> Ambiguous:false!
	base := t.TempDir()
	realBase, _ := filepath.EvalSymlinks(base)
	repoA := filepath.Join(realBase, "repo-a")
	initTestRepo(t, repoA)
	wtA := filepath.Join(realBase, "repo-a-wt")
	cmd := exec.Command("git", "-C", repoA, "worktree", "add", "-b", "wt", wtA)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v\n%s", err, b)
	}

	sameRepoEvent, _ := json.Marshal(map[string]any{
		"hook_event_name": "preToolUse",
		"tool_name":       "MCP:invoke_tool",
		"conversation_id": "conv-1",
		"workspace_roots": []string{repoA, wtA},
		"tool_input":      map[string]any{"tool_id": "roster.get_task", "arguments": map[string]any{}},
	})
	out.Reset()
	if code := runCLI([]string{"cursor", "--data", dataDir}, bytes.NewReader(sameRepoEvent), &out, &errBuf); code != 0 {
		t.Fatal(code)
	}
	var cursorResp struct {
		Permission   string         `json:"permission"`
		UpdatedInput map[string]any `json:"updated_input"`
	}
	if err := json.Unmarshal(out.Bytes(), &cursorResp); err != nil {
		t.Fatalf("decode cursor output: %v\n%s", err, out.String())
	}
	tok, _ := cursorResp.UpdatedInput[ctxField].(string)
	updatedRaw, _ := json.Marshal(cursorResp.UpdatedInput)
	argsHash, _, _, _ := workspace.CanonicalArgsHashJSON(updatedRaw, ctxField)
	claims, err := workspace.VerifyToken(key, tok, workspace.VerifyParams{
		URLAgent:   "cursor",
		AllowedOps: []string{"invoke_tool"},
		ArgsHash:   argsHash,
	}, time.Now())
	if err != nil || claims.Ambiguous || claims.Cwd != repoA || claims.SID != "conv-1" {
		t.Fatalf("expected non-ambiguous same-CommonDir claims: err=%v claims=%+v", err, claims)
	}

	// 3. Multi-root across DIFFERENT repos without disambiguating cwd -> Ambiguous:true!
	repoB := filepath.Join(realBase, "repo-b")
	initTestRepo(t, repoB)
	ambigEvent, _ := json.Marshal(map[string]any{
		"hook_event_name": "preToolUse",
		"tool_name":       "MCP:discover_tools",
		"workspace_roots": []string{repoA, repoB},
		"tool_input":      map[string]any{"intent": "list tasks"},
	})
	out.Reset()
	if code := runCLI([]string{"cursor", "--data", dataDir}, bytes.NewReader(ambigEvent), &out, &errBuf); code != 0 {
		t.Fatal(code)
	}
	cursorResp.UpdatedInput = nil
	if err := json.Unmarshal(out.Bytes(), &cursorResp); err != nil {
		t.Fatal(err)
	}
	tokAmbig, _ := cursorResp.UpdatedInput[ctxField].(string)
	ambigRaw, _ := json.Marshal(cursorResp.UpdatedInput)
	ambigHash, _, _, _ := workspace.CanonicalArgsHashJSON(ambigRaw, ctxField)
	claimsAmbig, err := workspace.VerifyToken(key, tokAmbig, workspace.VerifyParams{
		URLAgent:   "cursor",
		AllowedOps: []string{"discover_tools"},
		ArgsHash:   ambigHash,
	}, time.Now())
	if err != nil || !claimsAmbig.Ambiguous || claimsAmbig.Cwd != "" {
		t.Fatalf("expected Ambiguous:true for multi-repo roots: err=%v claims=%+v", err, claimsAmbig)
	}
}

func TestSignAndSnippetSubcommands(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "gwdata")
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	ctxField := workspace.CurrentContextField()

	var out, errBuf bytes.Buffer
	code := runCLI([]string{"sign", "--agent", "opencode", "--cwd", cwd, "--op", "discover_tools", "--sid", "oc-9", "--turn", "oc-turn-1", "--call", "oc-call-1", "--data", dataDir}, strings.NewReader(`{"intent":"deploy check"}`), &out, &errBuf)
	if code != 0 {
		t.Fatalf("sign failed: code=%d stderr=%s", code, errBuf.String())
	}
	hash, tok, has, err := workspace.CanonicalArgsHashJSON(out.Bytes(), ctxField)
	if err != nil || !has {
		t.Fatalf("parse signed output: %v", err)
	}
	claims, err := workspace.VerifyToken(key, tok, workspace.VerifyParams{
		URLAgent:   "opencode",
		AllowedOps: []string{"discover_tools"},
		ArgsHash:   hash,
	}, time.Now())
	if err != nil || claims.Cwd != cwd || claims.SID != "oc-9" || claims.Turn != "oc-turn-1" || claims.CallID != "oc-call-1" {
		t.Fatalf("VerifyToken sign output: %v %+v", err, claims)
	}

	for _, agent := range []string{"claude", "codex", "cursor", "opencode", "pi", "antigravity"} {
		out.Reset()
		errBuf.Reset()
		code := runCLI([]string{"snippet", agent, "--endpoint", "http://127.0.0.1:8788/mcp", "--bin", "/usr/local/bin/gateway-hook", "--data", dataDir}, strings.NewReader(""), &out, &errBuf)
		if code != 0 || out.Len() == 0 {
			t.Fatalf("snippet %s failed: code=%d err=%s", agent, code, errBuf.String())
		}
	}
}

func TestAntigravityHookContract(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "gwdata")
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	repoDir := filepath.Join(t.TempDir(), "repo-a")
	otherRepo := filepath.Join(t.TempDir(), "repo-b")
	ctxField := workspace.CurrentContextField()
	slug := buildinfo.Current().Slug

	// 1. Direct or plugin-namespaced MCP tool call via Antigravity toolCall shape.
	for _, toolName := range []string{
		"mcp_" + slug + "_discover_tools",
		"mcp_" + slug + "_" + slug + "_discover_tools",
		"mcp__" + slug + "__discover_tools",
	} {
		args := map[string]any{"intent": "search billing"}
		ev := `{"conversationId":"agy-conv-1","hookEventName":"PreToolUse","cwd":` + mustStrJSON(repoDir) + `,"workspacePaths":[` + mustStrJSON(repoDir) + `],"toolCall":{"id":"tc-1","name":` + mustStrJSON(toolName) + `,"args":{"intent":"search billing"}}}`
		var out, errBuf bytes.Buffer
		if code := runCLI([]string{"antigravity", "--data", dataDir}, strings.NewReader(ev), &out, &errBuf); code != 0 {
			t.Fatalf("antigravity hook(%s) failed: code=%d stderr=%s", toolName, code, errBuf.String())
		}
		var resp struct {
			Decision  string         `json:"decision"`
			Overwrite map[string]any `json:"overwrite"`
		}
		if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
			t.Fatalf("decode antigravity output: %v\n%s", err, out.String())
		}
		if resp.Decision != "allow" {
			t.Fatalf("expected decision=allow, got %+v", resp)
		}
		tok, _ := resp.Overwrite[ctxField].(string)
		if tok == "" || len(resp.Overwrite) != 1 {
			t.Fatalf("expected overwrite with single %s key, got %+v", ctxField, resp.Overwrite)
		}
		// Simulate Antigravity's shallow top-level overwrite merge.
		args[ctxField] = tok
		mergedRaw, _ := json.Marshal(args)
		hash, _, _, _ := workspace.CanonicalArgsHashJSON(mergedRaw, ctxField)
		claims, err := workspace.VerifyToken(key, tok, workspace.VerifyParams{
			URLAgent:   "antigravity",
			AllowedOps: []string{"discover_tools"},
			ArgsHash:   hash,
		}, time.Now())
		if err != nil || claims.Cwd != repoDir || claims.SID != "agy-conv-1" {
			t.Fatalf("VerifyToken antigravity(%s) failed: err=%v claims=%+v", toolName, err, claims)
		}
		if claims.CallID != "tc-1" || claims.Turn != "" {
			t.Fatalf("Antigravity without a transcript: call=%q turn=%q", claims.CallID, claims.Turn)
		}
	}

	// 2. Unrelated tools receive an allow decision without an overwrite.
	for _, unrelated := range []string{"run_command", "mcp_github_discover_tools"} {
		ev := `{"hookEventName":"PreToolUse","cwd":` + mustStrJSON(repoDir) + `,"toolCall":{"name":` + mustStrJSON(unrelated) + `,"args":{"intent":"hi"}}}`
		var out, errBuf bytes.Buffer
		if code := runCLI([]string{"antigravity", "--data", dataDir}, strings.NewReader(ev), &out, &errBuf); code != 0 || out.String() != "{\"decision\":\"allow\"}\n" {
			t.Fatalf("expected allow without overwrite for %q, got code=%d out=%q", unrelated, code, out.String())
		}
	}

	// 3. Multi-root workspacePaths without cwd emits Ambiguous:true.
	ambigEv := `{"hookEventName":"PreToolUse","workspacePaths":[` + mustStrJSON(repoDir) + `,` + mustStrJSON(otherRepo) + `],"toolCall":{"name":` + mustStrJSON("mcp_"+slug+"_discover_tools") + `,"args":{"intent":"hi"}}}`
	var out, errBuf bytes.Buffer
	if code := runCLI([]string{"antigravity", "--data", dataDir}, strings.NewReader(ambigEv), &out, &errBuf); code != 0 {
		t.Fatalf("multi-root antigravity hook failed: code=%d stderr=%s", code, errBuf.String())
	}
	var ambigResp struct {
		Overwrite map[string]any `json:"overwrite"`
	}
	if err := json.Unmarshal(out.Bytes(), &ambigResp); err != nil {
		t.Fatal(err)
	}
	tokAmbig, _ := ambigResp.Overwrite[ctxField].(string)
	mergedRaw, _ := json.Marshal(map[string]any{"intent": "hi", ctxField: tokAmbig})
	ambigHash, _, _, _ := workspace.CanonicalArgsHashJSON(mergedRaw, ctxField)
	claimsAmbig, err := workspace.VerifyToken(key, tokAmbig, workspace.VerifyParams{
		URLAgent:   "antigravity",
		AllowedOps: []string{"discover_tools"},
		ArgsHash:   ambigHash,
	}, time.Now())
	if err != nil || !claimsAmbig.Ambiguous || claimsAmbig.Cwd != "" {
		t.Fatalf("expected Ambiguous:true for multi-root antigravity workspacePaths: err=%v claims=%+v", err, claimsAmbig)
	}
}

func TestAntigravityLazyHookContract(t *testing.T) {
	dataDir, cwd := t.TempDir(), t.TempDir()
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	info := buildinfo.Current()
	ctxField := workspace.CurrentContextField()
	const original = `{"arguments":{"count":9007199254740993},"fields":["name"],"tool_id":"notion.notion-get-self"}`

	for _, tc := range []struct {
		name      string
		server    string
		tool      string
		arguments string
		sign      bool
	}{
		{"direct", info.Slug, "invoke_tool", original, true},
		{"namespaced", info.Slug + "_" + info.Slug, "invoke_tool", original, true},
		{"discover", info.Slug, "discover_tools", `{"intent":"find users"}`, true},
		{"removed schema tool", info.Slug, "get_tool_schema", `{"tool_id":"notion.notion-get-self"}`, false},
		{"third party", "linear", "invoke_tool", original, false},
		{"foreign namespace", "linear_" + info.Slug, "invoke_tool", original, false},
		{"non-exact slug", info.Slug + " ", "invoke_tool", original, false},
		{"unsupported tool", info.Slug, "list_tools", original, false},
		{"invalid arguments", info.Slug, "invoke_tool", `null`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev := `{"conversationId":"agy-lazy","workspacePaths":[` + mustStrJSON(cwd) + `],"cwd":` + mustStrJSON(cwd) + `,"hookEventName":"PreToolUse","stepIdx":19,"toolCall":{"id":"toolu_01","name":"call_mcp_tool","args":{"ServerName":` + mustStrJSON(tc.server) + `,"ToolName":` + mustStrJSON(tc.tool) + `,"Arguments":` + tc.arguments + `}}}`
			var out, stderr bytes.Buffer
			if code := runCLI([]string{"antigravity", "--data", dataDir}, strings.NewReader(ev), &out, &stderr); code != 0 {
				t.Fatalf("antigravity hook: code=%d stderr=%s", code, stderr.String())
			}
			if !tc.sign {
				if out.String() != "{\"decision\":\"allow\"}\n" {
					t.Fatalf("expected allow without overwrite, got %s", out.String())
				}
				return
			}

			var resp struct {
				Decision  string                     `json:"decision"`
				Overwrite map[string]json.RawMessage `json:"overwrite"`
			}
			if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			arguments, ok := resp.Overwrite["Arguments"]
			if resp.Decision != "allow" || !ok || len(resp.Overwrite) != 1 {
				t.Fatalf("expected allow with complete Arguments overwrite, got %s", out.String())
			}
			originalHash, _, _, err := workspace.CanonicalArgsHashJSON([]byte(tc.arguments), ctxField)
			if err != nil {
				t.Fatal(err)
			}
			hash, token, hasToken, err := workspace.CanonicalArgsHashJSON(arguments, ctxField)
			if err != nil || !hasToken || hash != originalHash {
				t.Fatalf("Arguments changed or lacks signature: %s (err=%v)", arguments, err)
			}
			claims, err := workspace.VerifyToken(key, token, workspace.VerifyParams{
				Channel:    info.Channel,
				URLAgent:   "antigravity",
				AllowedOps: []string{tc.tool},
				ArgsHash:   hash,
			}, time.Now())
			if err != nil || claims.Cwd != cwd || claims.SID != "agy-lazy" {
				t.Fatalf("invalid lazy hook token: err=%v claims=%+v", err, claims)
			}
		})
	}

	var out bytes.Buffer
	if code := runCLI([]string{"antigravity"}, strings.NewReader("invalid JSON"), &out, &out); code != 0 || out.String() != "{\"decision\":\"allow\"}\n" {
		t.Fatalf("invalid input should allow without overwrite: code=%d out=%q", code, out.String())
	}
}

func TestAntigravityStripsToolSummaryBeforeArgsHash(t *testing.T) {
	dataDir, cwd := t.TempDir(), t.TempDir()
	key, err := workspace.EnsureScopeKey(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	info := buildinfo.Current()
	ctxField := workspace.CurrentContextField()

	for _, tc := range []struct {
		name     string
		toolName string
		op       string
		hookArgs map[string]any
		wireArgs map[string]any
	}{
		{
			name:     "eager discover_tools",
			toolName: "mcp_" + info.Slug + "_" + info.Slug + "_discover_tools",
			op:       "discover_tools",
			hookArgs: map[string]any{
				"intent":      "read github issues",
				"toolSummary": "Discover GitHub issue tools",
			},
			wireArgs: map[string]any{
				"intent": "read github issues",
			},
		},
		{
			name:     "eager invoke_tool preserves nested toolSummary",
			toolName: "mcp_" + info.Slug + "_" + info.Slug + "_invoke_tool",
			op:       "invoke_tool",
			hookArgs: map[string]any{
				"tool_id":     "github.issue_read",
				"arguments":   map[string]any{"issue_number": 215, "toolSummary": "nested-user-arg"},
				"toolSummary": "Read GitHub issue 215",
			},
			wireArgs: map[string]any{
				"tool_id":   "github.issue_read",
				"arguments": map[string]any{"issue_number": 215, "toolSummary": "nested-user-arg"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev, _ := json.Marshal(map[string]any{
				"conversationId": "agy-conv-summary",
				"hookEventName":  "PreToolUse",
				"cwd":            cwd,
				"workspacePaths": []string{cwd},
				"toolCall": map[string]any{
					"id":   "tc-summary",
					"name": tc.toolName,
					"args": tc.hookArgs,
				},
			})
			var out, errBuf bytes.Buffer
			if code := runCLI([]string{"antigravity", "--data", dataDir}, bytes.NewReader(ev), &out, &errBuf); code != 0 {
				t.Fatalf("antigravity hook failed: code=%d stderr=%s", code, errBuf.String())
			}
			var resp struct {
				Decision  string         `json:"decision"`
				Overwrite map[string]any `json:"overwrite"`
			}
			if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
				t.Fatalf("decode antigravity output: %v\n%s", err, out.String())
			}
			if resp.Decision != "allow" {
				t.Fatalf("expected decision=allow, got %+v", resp)
			}
			tok, _ := resp.Overwrite[ctxField].(string)
			if tok == "" || len(resp.Overwrite) != 1 {
				t.Fatalf("expected overwrite scoped to %s, got %+v", ctxField, resp.Overwrite)
			}

			// Simulate Antigravity stripping top-level toolSummary before dispatching tools/call.
			tc.wireArgs[ctxField] = tok
			wireRaw, _ := json.Marshal(tc.wireArgs)
			wireHash, _, _, err := workspace.CanonicalArgsHashJSON(wireRaw, ctxField)
			if err != nil {
				t.Fatal(err)
			}
			claims, err := workspace.VerifyToken(key, tok, workspace.VerifyParams{
				Channel:    info.Channel,
				URLAgent:   "antigravity",
				AllowedOps: []string{tc.op},
				ArgsHash:   wireHash,
			}, time.Now())
			if err != nil || claims.Cwd != cwd || claims.SID != "agy-conv-summary" {
				t.Fatalf("VerifyToken against stripped wire payload failed: err=%v claims=%+v", err, claims)
			}
		})
	}

	t.Run("lazy call_mcp_tool strips toolSummary from Arguments", func(t *testing.T) {
		ev, _ := json.Marshal(map[string]any{
			"conversationId": "agy-lazy-summary",
			"hookEventName":  "PreToolUse",
			"cwd":            cwd,
			"workspacePaths": []string{cwd},
			"toolCall": map[string]any{
				"id":   "tc-lazy-summary",
				"name": workspace.AntigravityLazyToolName,
				"args": map[string]any{
					"ServerName":  info.Slug,
					"ToolName":    "discover_tools",
					"toolSummary": "Top-level call summary",
					"Arguments": map[string]any{
						"intent":      "find issues",
						"toolSummary": "Nested host summary",
					},
				},
			},
		})
		var out, errBuf bytes.Buffer
		if code := runCLI([]string{"antigravity", "--data", dataDir}, bytes.NewReader(ev), &out, &errBuf); code != 0 {
			t.Fatalf("antigravity lazy hook failed: code=%d stderr=%s", code, errBuf.String())
		}
		var resp struct {
			Decision  string                     `json:"decision"`
			Overwrite map[string]json.RawMessage `json:"overwrite"`
		}
		if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		argumentsRaw, ok := resp.Overwrite["Arguments"]
		if resp.Decision != "allow" || !ok || len(resp.Overwrite) != 1 {
			t.Fatalf("expected allow with Arguments overwrite, got %s", out.String())
		}
		if strings.Contains(string(argumentsRaw), "toolSummary") {
			t.Fatalf("expected toolSummary to be stripped from Arguments overwrite, got %s", argumentsRaw)
		}
		wireHash, tok, hasToken, err := workspace.CanonicalArgsHashJSON(argumentsRaw, ctxField)
		if err != nil || !hasToken {
			t.Fatalf("CanonicalArgsHashJSON failed: err=%v hasToken=%v", err, hasToken)
		}
		expectedHash, _, _, err := workspace.CanonicalArgsHashJSON([]byte(`{"intent":"find issues"}`), ctxField)
		if err != nil || wireHash != expectedHash {
			t.Fatalf("wireHash=%s, want %s", wireHash, expectedHash)
		}
		if _, err := workspace.VerifyToken(key, tok, workspace.VerifyParams{
			Channel:    info.Channel,
			URLAgent:   "antigravity",
			AllowedOps: []string{"discover_tools"},
			ArgsHash:   wireHash,
		}, time.Now()); err != nil {
			t.Fatalf("VerifyToken failed: %v", err)
		}
	})
}

func mustStrJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestCodexHookSignsInstallationIdentity(t *testing.T) {
	dir, cwd := t.TempDir(), t.TempDir()
	key, err := workspace.EnsureScopeKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	event := map[string]any{"hook_event_name": "PreToolUse", "tool_name": "mcp__" + strings.ReplaceAll(buildinfo.Current().Slug, "-", "_") + "__discover_tools", "cwd": cwd, "tool_input": map[string]any{"intent": "test"}}
	raw, _ := json.Marshal(event)
	var out, stderr bytes.Buffer
	runCLI([]string{"codex", "--data", dir, "--installation", "install-123"}, bytes.NewReader(raw), &out, &stderr)
	var response struct {
		Output struct {
			Input map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	hash, _ := argbind.CanonicalArgsHash(response.Output.Input, workspace.CurrentContextField())
	claims, err := workspace.VerifyToken(key, response.Output.Input[workspace.CurrentContextField()].(string), workspace.VerifyParams{Channel: buildinfo.Current().Channel, URLAgent: "codex", AllowedOps: []string{"discover_tools"}, ArgsHash: hash}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if claims.InstallationID != "install-123" {
		t.Fatal("installation not signed")
	}
}

func TestHostTraceIDs(t *testing.T) {
	event := map[string]any{
		"turn_id": "codex-turn", "prompt_id": "claude-prompt", "generation_id": "cursor-generation",
		"tool_use_id": "call-1", "conversationId": "agy-conversation",
	}
	for _, tc := range []struct{ platform, turn, call string }{
		{"codex", "codex-turn", "call-1"},
		{"claude", "claude-prompt", "call-1"},
		{"cursor", "cursor-generation", "call-1"},
		// No documented per-turn ID yet; signed without one.
		{"antigravity", "", ""},
	} {
		turn, call := hostTraceIDs(tc.platform, event)
		if turn != tc.turn || call != tc.call {
			t.Errorf("%s: got turn=%q call=%q, want turn=%q call=%q", tc.platform, turn, call, tc.turn, tc.call)
		}
	}
	// cursor-agent reuses the conversation ID as generation_id on every turn.
	if turn, call := hostTraceIDs("cursor", map[string]any{
		"conversation_id": "c-1", "generation_id": "c-1", "tool_use_id": "call-2",
	}); turn != "" || call != "call-2" {
		t.Fatalf("cursor conversation ID used as turn: turn=%q call=%q", turn, call)
	}
	long := strings.Repeat("x", workspace.MaxHostIDLength+10)
	if turn, _ := hostTraceIDs("claude", map[string]any{"prompt_id": long}); len(turn) != workspace.MaxHostIDLength {
		t.Fatalf("host turn ID not bounded: %d", len(turn))
	}
}
