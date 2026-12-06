package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

const hookStdinLimit = 1 << 20

func main() {
	code := runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	os.Exit(code)
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	sub := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(args[0])), "--")
	rest := args[1:]

	switch sub {
	case "claude", "codex", "cursor", "antigravity":
		fs := flag.NewFlagSet("gateway-hook "+sub, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		dataDir := fs.String("data", "", "Gateway data directory")
		event := fs.String("event", "", "Fallback host event name")
		baseURL := fs.String("url", "", "Gateway base URL")
		installation := fs.String("installation", "", "Plugin installation identity")
		if err := fs.Parse(rest); err != nil {
			_ = emitEventNoop(sub, *event, stdout)
			return 0
		}
		// Host hooks fail open on internal/missing-key errors so the host never hangs;
		// when Gateway enforce==true, missing _gw_ctx is deterministically rejected with 403 scope_required.
		if err := handleHostHook(context.Background(), hostHookOptions{
			Platform:        sub,
			Event:           *event,
			URL:             *baseURL,
			ExplicitDataDir: *dataDir,
			InstallationID:  *installation,
			Stdin:           stdin,
			Stdout:          stdout,
		}); err != nil {
			_ = emitEventNoop(sub, *event, stdout)
		}
		return 0

	case "context":
		runContext(rest, stdout)
		return 0

	case "sign":
		fs := flag.NewFlagSet("gateway-hook sign", flag.ContinueOnError)
		fs.SetOutput(stderr)
		agent := fs.String("agent", "", "Coding agent id (opencode|pi)")
		cwd := fs.String("cwd", "", "Session working directory")
		op := fs.String("op", "", "Gateway meta-tool name")
		sid := fs.String("sid", "", "Optional session identifier")
		turn := fs.String("turn", "", "Optional host turn identifier (one user message)")
		callID := fs.String("call", "", "Optional host tool call identifier")
		dataDir := fs.String("data", "", "Gateway data directory")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		if err := handleSign(signCommandOptions{
			Agent:           *agent,
			Cwd:             *cwd,
			Op:              *op,
			SID:             *sid,
			Turn:            *turn,
			CallID:          *callID,
			ExplicitDataDir: *dataDir,
			Stdin:           stdin,
			Stdout:          stdout,
		}); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		return 0

	case "snippet":
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			_, _ = fmt.Fprintln(stderr, "usage: gateway-hook snippet <claude|codex|cursor|opencode|pi|antigravity> [--endpoint <url>] [--bin <path>] [--data <dir>]")
			return 2
		}
		targetAgent := strings.ToLower(strings.TrimSpace(rest[0]))
		fs := flag.NewFlagSet("gateway-hook snippet", flag.ContinueOnError)
		fs.SetOutput(stderr)
		endpoint := fs.String("endpoint", "", "Gateway MCP URL")
		binPath := fs.String("bin", "", "Hook binary path")
		dataDir := fs.String("data", "", "Gateway data directory")
		if err := fs.Parse(rest[1:]); err != nil {
			return 2
		}
		spec, err := workspace.BuildSnippet(workspace.SnippetOptions{
			Agent:    targetAgent,
			Endpoint: *endpoint,
			BinPath:  *binPath,
			DataDir:  *dataDir,
		})
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 2
		}
		out := spec.Snippet
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		_, _ = io.WriteString(stdout, out)
		return 0

	case "help", "-h", "version":
		if sub == "version" {
			_, _ = fmt.Fprintf(stdout, "%s %s (%s)\n", buildinfo.Current().Slug+"-hook", buildinfo.Current().Version, buildinfo.Current().Channel)
			return 0
		}
		printUsage(stdout)
		return 0

	default:
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "usage:")
	_, _ = fmt.Fprintln(w, "  gateway-hook <claude|codex|cursor|antigravity> [--data <dir>] [--url <url>] [--event <name>] [--installation <id>]")
	_, _ = fmt.Fprintln(w, "  gateway-hook context --agent <agent> --cwd <dir> [--sid <id>] [--event snapshot|session_start|prompt] [--url <url>] [--data <dir>]")
	_, _ = fmt.Fprintln(w, "  gateway-hook sign --agent <opencode|pi> --cwd <dir> --op <tool> [--sid <id>] [--data <dir>]")
	_, _ = fmt.Fprintln(w, "  gateway-hook snippet <claude|codex|cursor|opencode|pi|antigravity> [--endpoint <url>] [--bin <path>] [--data <dir>]")
}

func emitHostNoop(platform string, stdout io.Writer) error {
	var response string
	switch platform {
	case "antigravity":
		response = "{\"decision\":\"allow\"}\n"
	case "cursor":
		response = "{}\n"
	default:
		return nil
	}
	_, err := io.WriteString(stdout, response)
	return err
}

func readBoundedJSONObject(r io.Reader) (map[string]any, []byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, hookStdinLimit+1))
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > hookStdinLimit {
		return nil, nil, errors.New("hook input exceeds 1 MiB limit")
	}
	// Windows PowerShell can add a UTF-8 BOM when redirecting stdin.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(raw) {
		return nil, nil, errors.New("hook input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return nil, raw, err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, raw, errors.New("trailing JSON data in hook input")
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return nil, raw, errors.New("hook input must be a JSON object")
	}
	return obj, raw, nil
}

func extractHostToolCall(platform string, event map[string]any) (string, map[string]any, bool) {
	if platform == "antigravity" {
		tc, ok := firstObject(event, "toolCall", "tool_call")
		if !ok {
			return "", nil, false
		}
		name := firstString(tc, "name")
		args, hasArgs := firstObject(tc, "args", "arguments")
		return name, args, hasArgs
	}
	name := firstString(event, "tool_name", "toolName")
	inputObj, hasInput := firstObject(event, "tool_input", "toolInput")
	return name, inputObj, hasInput
}

type hostHookOptions struct {
	Event           string
	URL             string
	Platform        string
	ExplicitDataDir string
	InstallationID  string
	Stdin           io.Reader
	Stdout          io.Writer
}

func handleHostHook(ctx context.Context, opts hostHookOptions) error {
	platform := opts.Platform
	stdout := opts.Stdout
	event, _, err := readBoundedJSONObject(opts.Stdin)
	if err != nil {
		return emitEventNoop(platform, opts.Event, stdout)
	}

	eventName := firstString(event, "hook_event_name", "hookEventName")
	if eventName == "" {
		eventName = opts.Event
	}
	if mode := lifecycleMode(platform, eventName); mode != "" {
		return handleLifecycle(ctx, opts, event, eventName, mode)
	}
	toolName, inputObj, hasInput := extractHostToolCall(platform, event)
	if !hasInput {
		return emitHostNoop(platform, stdout)
	}

	var op string

	switch platform {
	case "claude", "codex":
		if eventName != "" && eventName != "PreToolUse" {
			return emitHostNoop(platform, stdout)
		}
		matchedOp, ok := matchNativeMetaTool(toolName)
		if !ok {
			return emitHostNoop(platform, stdout)
		}
		op = matchedOp

	case "cursor":
		if eventName != "" && eventName != "preToolUse" {
			return emitHostNoop(platform, stdout)
		}
		matchedOp, ok := matchCursorMetaTool(toolName)
		if !ok {
			return emitHostNoop(platform, stdout)
		}
		if !workspace.MatchesMetaToolInputShape(matchedOp, inputObj) {
			return emitHostNoop(platform, stdout)
		}
		op = matchedOp

	case "antigravity":
		if eventName != "" && eventName != "PreToolUse" && eventName != "pre_tool_execution" {
			return emitHostNoop(platform, stdout)
		}
		matchedOp, metaArgs, ok := extractAntigravityMetaTool(toolName, inputObj)
		if !ok {
			return emitHostNoop(platform, stdout)
		}
		op = matchedOp
		inputObj = metaArgs

	default:
		return emitHostNoop(platform, stdout)
	}

	cwd, ambiguous, sid := hostWorkspace(ctx, platform, event)
	if (platform == "claude" || platform == "codex") && !filepath.IsAbs(cwd) {
		return emitHostNoop(platform, stdout)
	}

	key, err := workspace.LoadScopeKey(opts.ExplicitDataDir)
	if err != nil {
		// Key not yet initialized: exit 0 with noop output so host is never blocked.
		return emitHostNoop(platform, stdout)
	}

	turn, callID := hostTraceIDs(platform, event)
	updated, err := injectSignedToken(tokenInjection{
		Key:            key,
		Agent:          platform,
		Cwd:            cwd,
		Ambiguous:      ambiguous,
		Op:             op,
		SID:            sanitizeSID(sid),
		Turn:           turn,
		CallID:         callID,
		InstallationID: opts.InstallationID,
		Input:          inputObj,
	})
	if err != nil {
		return emitHostNoop(platform, stdout)
	}

	switch platform {
	case "cursor":
		return writeCompactJSONLine(stdout, map[string]any{
			"permission":    "allow",
			"updated_input": updated,
		})
	case "antigravity":
		ctxField := workspace.CurrentContextField()
		overwrite := map[string]any{ctxField: updated[ctxField]}
		if toolName == workspace.AntigravityLazyToolName {
			// Antigravity applies overwrite at the top level, replacing Arguments.
			overwrite = map[string]any{"Arguments": updated}
		}
		return writeCompactJSONLine(stdout, map[string]any{
			"decision":  "allow",
			"overwrite": overwrite,
		})
	default:
		return writeCompactJSONLine(stdout, map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":      "PreToolUse",
				"permissionDecision": "allow",
				"updatedInput":       updated,
			},
		})
	}
}

type signCommandOptions struct {
	Agent           string
	Cwd             string
	Op              string
	SID             string
	Turn            string
	CallID          string
	ExplicitDataDir string
	Stdin           io.Reader
	Stdout          io.Writer
}

func handleSign(opts signCommandOptions) error {
	agent := strings.ToLower(strings.TrimSpace(opts.Agent))
	if !workspace.IsKnownAgent(agent) {
		return fmt.Errorf("invalid --agent %q (expected opencode or pi)", agent)
	}
	cwd := strings.TrimSpace(opts.Cwd)
	if cwd == "" || !filepath.IsAbs(cwd) {
		return errors.New("--cwd must be a non-empty absolute path")
	}
	op, ok := normalizeMetaToolOp(opts.Op)
	inputObj, rawBytes, err := readBoundedJSONObject(opts.Stdin)
	if err != nil {
		return fmt.Errorf("invalid tool_input JSON on stdin: %w", err)
	}
	if !ok {
		// Unrelated tool: pass input through untouched.
		return writeCompactJSONLine(opts.Stdout, inputObj)
	}

	key, err := workspace.LoadScopeKey(opts.ExplicitDataDir)
	if err != nil {
		// Key not yet initialized: fail open without mutating input so host never breaks.
		trimmed := bytes.TrimSpace(rawBytes)
		if len(trimmed) > 0 {
			_, werr := opts.Stdout.Write(append(trimmed, '\n'))
			return werr
		}
		return writeCompactJSONLine(opts.Stdout, inputObj)
	}

	updated, err := injectSignedToken(tokenInjection{
		Key:    key,
		Agent:  agent,
		Cwd:    cwd,
		Op:     op,
		SID:    sanitizeSID(opts.SID),
		Turn:   sanitizeSID(opts.Turn),
		CallID: sanitizeSID(opts.CallID),
		Input:  inputObj,
	})
	if err != nil {
		return err
	}
	return writeCompactJSONLine(opts.Stdout, updated)
}

type tokenInjection struct {
	Key            []byte
	Agent          string
	Cwd            string
	Ambiguous      bool
	Op             string
	SID            string
	Turn           string
	CallID         string
	InstallationID string
	Input          map[string]any
}

func injectSignedToken(req tokenInjection) (map[string]any, error) {
	ctxField := workspace.CurrentContextField()
	updated := make(map[string]any, len(req.Input)+1)
	for k, v := range req.Input {
		if k == ctxField {
			continue // Strip ONLY the current channel's _gw_ctx* field.
		}
		updated[k] = v
	}

	argsHash, err := argbind.CanonicalArgsHash(updated, ctxField)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	tok, err := workspace.SignToken(req.Key, workspace.Claims{
		InstallationID: req.InstallationID,
		V:              workspace.TokenVersion,
		Channel:        buildinfo.Current().Channel,
		Agent:          req.Agent,
		Cwd:            req.Cwd,
		Ambiguous:      req.Ambiguous,
		Op:             req.Op,
		ArgsHash:       argsHash,
		SID:            req.SID,
		Turn:           req.Turn,
		CallID:         req.CallID,
		IAT:            now,
		EXP:            now + int64(workspace.TokenTTL/time.Second),
	})
	if err != nil {
		return nil, err
	}
	updated[ctxField] = tok
	return updated, nil
}

func matchNativeMetaTool(toolName string) (string, bool) {
	re, err := regexp.Compile(workspace.NativePreToolMatcher(buildinfo.Current().Slug))
	if err != nil {
		return "", false
	}
	m := re.FindStringSubmatch(strings.TrimSpace(toolName))
	if len(m) != 2 {
		return "", false
	}
	return m[1], true
}

var cursorMetaToolRe = regexp.MustCompile(workspace.CursorPreToolMatcher())

func matchCursorMetaTool(toolName string) (string, bool) {
	m := cursorMetaToolRe.FindStringSubmatch(strings.TrimSpace(toolName))
	if len(m) != 2 {
		return "", false
	}
	return m[1], true
}

const antigravityHostToolSummaryKey = "toolSummary"

func stripAntigravityHostArgs(args map[string]any) map[string]any {
	if _, exists := args[antigravityHostToolSummaryKey]; !exists {
		return args
	}
	cleaned := make(map[string]any, len(args)-1)
	for k, v := range args {
		if k == antigravityHostToolSummaryKey {
			continue
		}
		cleaned[k] = v
	}
	return cleaned
}

func extractAntigravityMetaTool(toolName string, args map[string]any) (string, map[string]any, bool) {
	if toolName != workspace.AntigravityLazyToolName {
		op, ok := matchAntigravityMetaTool(toolName)
		if !ok {
			return "", nil, false
		}
		return op, stripAntigravityHostArgs(args), true
	}

	slug := buildinfo.Current().Slug
	server := firstString(args, "ServerName")
	op := firstString(args, "ToolName")
	if (server != slug && server != slug+"_"+slug) || !workspace.IsMetaTool(op) {
		return "", nil, false
	}
	arguments, ok := firstObject(args, "Arguments")
	if !ok {
		return "", nil, false
	}
	return op, stripAntigravityHostArgs(arguments), true
}

var antigravityEagerToolRe = regexp.MustCompile(workspace.AntigravityEagerToolMatcher(buildinfo.Current().Slug))

func matchAntigravityMetaTool(toolName string) (string, bool) {
	m := antigravityEagerToolRe.FindStringSubmatch(strings.TrimSpace(toolName))
	if len(m) != 2 {
		return "", false
	}
	return m[1], true
}

func normalizeMetaToolOp(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if workspace.IsMetaTool(s) {
		return s, true
	}
	if op, ok := matchNativeMetaTool(s); ok {
		return op, true
	}
	if op, ok := matchAntigravityMetaTool(s); ok {
		return op, true
	}
	if op, ok := matchCursorMetaTool(s); ok {
		return op, true
	}
	re, err := regexp.Compile(workspace.PluginToolMatcher(buildinfo.Current().Slug))
	if err == nil {
		if m := re.FindStringSubmatch(s); len(m) == 2 {
			return m[1], true
		}
	}
	return "", false
}

func hostWorkspace(ctx context.Context, platform string, event map[string]any) (cwd string, ambiguous bool, sid string) {
	switch platform {
	case "cursor":
		cwd, ambiguous = resolveWorkspaceWithRoots(ctx, event, "workspace_roots")
		sid = firstString(event, "conversation_id", "session_id")
	case "antigravity":
		cwd, ambiguous = resolveWorkspaceWithRoots(ctx, event, "workspacePaths", "workspace_paths", "workspace_roots")
		sid = firstString(event, "conversationId", "conversation_id", "sessionId", "session_id")
	default:
		cwd = strings.TrimSpace(firstString(event, "cwd"))
		sid = firstString(event, "session_id", "sessionId")
	}
	return cwd, ambiguous, sid
}

func resolveWorkspaceWithRoots(ctx context.Context, event map[string]any, rootKeys ...string) (cwd string, ambiguous bool) {
	rawCwd := strings.TrimSpace(firstString(event, "cwd"))
	if rawCwd != "" && !filepath.IsAbs(rawCwd) {
		return "", true
	}

	roots, rootsValid := extractWorkspaceRoots(event, rootKeys...)
	if !rootsValid {
		return "", true
	}

	if len(roots) == 0 {
		if rawCwd != "" {
			return rawCwd, false
		}
		return "", true
	}

	if len(roots) == 1 {
		r0 := roots[0]
		if rawCwd == "" {
			return r0, false
		}
		if pathWithinOrSameRepo(ctx, rawCwd, r0) {
			return rawCwd, false
		}
		return "", true
	}

	// Multi-root workspace:
	// 1. If explicit cwd falls within one of workspace_roots, use cwd.
	if rawCwd != "" {
		evalCwd := evalOrClean(rawCwd)
		matchedRoots := 0
		for _, r := range roots {
			if workspace.HasPathPrefix(evalCwd, evalOrClean(r)) {
				matchedRoots++
			}
		}
		if matchedRoots == 1 {
			return rawCwd, false
		}
		if matchedRoots > 1 {
			// Nested workspace roots: cwd itself resolves to the innermost repo/dir.
			return rawCwd, false
		}
	}

	// 2. Check if all workspace_roots resolve to the exact same Git CommonDir
	// (e.g. main checkout + linked git worktree opened together).
	var sharedCommon string
	for i, r := range roots {
		info, err := workspace.Identify(ctx, r)
		if err != nil || info.Kind != workspace.KindGit || info.CommonDir == "" {
			return "", true
		}
		if i == 0 {
			sharedCommon = info.CommonDir
		} else if info.CommonDir != sharedCommon {
			return "", true
		}
	}
	if sharedCommon != "" {
		return roots[0], false
	}
	return "", true
}

func pathWithinOrSameRepo(ctx context.Context, cwd, root string) bool {
	if workspace.HasPathPrefix(evalOrClean(cwd), evalOrClean(root)) {
		return true
	}
	cInfo, err1 := workspace.Identify(ctx, cwd)
	rInfo, err2 := workspace.Identify(ctx, root)
	if err1 == nil && err2 == nil && cInfo.Kind == workspace.KindGit && rInfo.Kind == workspace.KindGit && cInfo.CommonDir != "" && cInfo.CommonDir == rInfo.CommonDir {
		return true
	}
	return false
}

func extractWorkspaceRoots(event map[string]any, keys ...string) ([]string, bool) {
	if len(keys) == 0 {
		keys = []string{"workspace_roots"}
	}
	var rawVal any
	var exists bool
	for _, k := range keys {
		if val, ok := event[k]; ok {
			rawVal, exists = val, true
			break
		}
	}
	if !exists || rawVal == nil {
		return nil, true
	}
	arr, ok := rawVal.([]any)
	if !ok {
		return nil, false
	}
	var out []string
	for _, elem := range arr {
		s, ok := elem.(string)
		s = strings.TrimSpace(s)
		if !ok || s == "" || !filepath.IsAbs(s) {
			return nil, false
		}
		evalS := evalOrClean(s)
		dup := false
		for _, existing := range out {
			if evalOrClean(existing) == evalS {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, s)
		}
	}
	return out, true
}

func evalOrClean(p string) string {
	if resolved, err := workspace.ResolvePath(p); err == nil {
		return workspace.CleanAnchorPath(resolved)
	}
	return workspace.CleanAnchorPath(p)
}

func firstString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok {
			return v
		}
	}
	return ""
}

func firstObject(obj map[string]any, keys ...string) (map[string]any, bool) {
	for _, k := range keys {
		if v, ok := obj[k].(map[string]any); ok {
			return v, true
		}
	}
	return nil, false
}

// hostTraceIDs reads the host's turn and tool call identifiers from a hook
// event. Hosts without a documented turn ID return "" and their calls are
// grouped only by an incoming W3C trace context, if any.
//   - Codex: turn_id
//   - Claude Code: prompt_id ("UUID identifying the user prompt currently being processed")
//   - Antigravity: user input step in the local transcript and toolCall.id
//   - Cursor: generation_id ("changes with every user message"). cursor-agent
//     2026.11.22 sends generation_id equal to conversation_id on every turn
//     and fires no beforeSubmitPrompt hook, so an ID equal to the conversation
//     is not a turn: using it would merge a whole conversation into one turn.
func hostTraceIDs(platform string, event map[string]any) (turn, callID string) {
	switch platform {
	case "codex":
		turn = firstString(event, "turn_id", "turnId")
	case "claude":
		turn = firstString(event, "prompt_id", "promptId")
	case "cursor":
		turn = firstString(event, "generation_id", "generationId")
		if turn == firstString(event, "conversation_id", "conversationId") {
			turn = ""
		}
	case "antigravity":
		call, _ := firstObject(event, "toolCall", "tool_call")
		return antigravityTraceTurn(event), sanitizeSID(firstString(call, "id"))
	default:
		return "", ""
	}
	return sanitizeSID(turn), sanitizeSID(firstString(event, "tool_use_id", "toolUseId"))
}

func sanitizeSID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 256 {
		return s[:256]
	}
	return s
}

func writeCompactJSONLine(w io.Writer, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}
