package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

var MetaToolNames = []string{"discover_tools", "invoke_tool"}

func IsMetaTool(name string) bool {
	return slices.Contains(MetaToolNames, name)
}

// MetaToolShape describes the required and allowed top-level argument keys for
// a Gateway meta-tool so prefix-less hooks (e.g. Cursor MCP:<tool>) only sign
// payloads matching Gateway's contract.
type MetaToolShape struct {
	RequiredStrings []string
	RequiredObjects []string
	AllowedFields   []string
}

var metaToolShapes = map[string]MetaToolShape{
	"discover_tools": {
		RequiredStrings: []string{"intent"},
		AllowedFields:   []string{"intent", "context", "services"},
	},
	"invoke_tool": {
		RequiredStrings: []string{"tool_id"},
		RequiredObjects: []string{"arguments"},
		AllowedFields:   []string{"tool_id", "arguments", "approval_id"},
	},
}

// MatchesMetaToolInputShape reports whether input conforms to the required and
// allowed top-level fields for op (ignoring reserved _gw_ctx* fields).
func MatchesMetaToolInputShape(op string, input map[string]any) bool {
	if input == nil {
		return false
	}
	shape, ok := metaToolShapes[op]
	if !ok {
		return false
	}
	for _, field := range shape.RequiredStrings {
		val, ok := input[field].(string)
		if !ok || val == "" {
			return false
		}
	}
	for _, field := range shape.RequiredObjects {
		if _, ok := input[field].(map[string]any); !ok {
			return false
		}
	}
	for key := range input {
		if argbind.IsReservedContextField(key) {
			continue
		}
		if !slices.Contains(shape.AllowedFields, key) {
			return false
		}
	}
	return true
}

// SlugRegex returns a regular-expression fragment matching both hyphen and
// underscore normalizations of slug (e.g. "mcp[-_]gateway[-_]dev").
func SlugRegex(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		slug = buildinfo.Current().Slug
	}
	parts := strings.FieldsFunc(slug, func(r rune) bool {
		return r == '-' || r == '_'
	})
	if len(parts) == 0 {
		return regexp.QuoteMeta(slug)
	}
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = regexp.QuoteMeta(p)
	}
	return strings.Join(escaped, "[-_]")
}

// NativePreToolMatcher returns the PreToolUse regex for Claude Code and Codex CLI,
// matching both direct MCP registrations (mcp__<slug>__<tool>) and Claude Code
// plugin-namespaced registrations (mcp__plugin_<plugin>_<slug>__<tool>).
func NativePreToolMatcher(slug string) string {
	return "^mcp__(?:plugin_[A-Za-z0-9_-]+?_)?" + SlugRegex(slug) + "__(discover_tools|invoke_tool)$"
}

// CursorPreToolMatcher returns the preToolUse regex for Cursor.
func CursorPreToolMatcher() string {
	return "^MCP:(discover_tools|invoke_tool)$"
}

const AntigravityLazyToolName = "call_mcp_tool"

// AntigravityPreToolMatcher matches eager Gateway tools and the shared lazy MCP wrapper.
func AntigravityPreToolMatcher(slug string) string {
	return AntigravityEagerToolMatcher(slug) + "|^" + AntigravityLazyToolName + "$"
}

// AntigravityEagerToolMatcher captures a Gateway meta-tool name from a direct
// or plugin-namespaced eager registration.
func AntigravityEagerToolMatcher(slug string) string {
	sr := SlugRegex(slug)
	return "^(?:mcp__(?:(?:plugin_)?[A-Za-z0-9_-]+?_)?" + sr + "__|mcp_(?:" + sr + "_){1,2})(discover_tools|invoke_tool)$"
}

// PluginToolMatcher returns the regex string matching Gateway meta-tools in
// OpenCode and Pi (including direct and plugin-namespaced forms).
func PluginToolMatcher(slug string) string {
	return "^(?:mcp__(?:plugin_[A-Za-z0-9_-]+?_)?)?(?:" + SlugRegex(slug) + ")[-_]{1,2}(discover_tools|invoke_tool)$"
}

// PluginToolRegexLiteral returns the JS/TS regex literal matching Gateway
// meta-tools in OpenCode and Pi (including direct and plugin-namespaced forms).
func PluginToolRegexLiteral(slug string) string {
	return "/" + PluginToolMatcher(slug) + "/"
}

// ResolveHookBinary returns the best available hook binary path without mutating
// the user's home directory. Callers that want to install or update the hook
// binary in ~/.<slug>/bin must invoke SyncHookBinary explicitly.
func ResolveHookBinary(homeDir, dataDir string) string {
	_ = dataDir
	if strings.TrimSpace(homeDir) == "" {
		homeDir, _ = resolveHomeDir()
	}
	installed := DefaultHookBinPath(homeDir)
	if isExecutableFile(installed) {
		return installed
	}
	if built := FindBuiltHookBinary(); built != "" {
		return built
	}
	return installed
}

func isExecutableFile(p string) bool {
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(p), ".exe")
	}
	return info.Mode()&0111 != 0
}

// SameFilePath reports whether a and b refer to the same file path, resolving
// symlinks when both resolve cleanly and falling back to a lexical comparison.
func SameFilePath(a, b string) bool {
	ra, ea := ResolvePath(a)
	rb, eb := ResolvePath(b)
	if ea == nil && eb == nil {
		return CleanAnchorPath(ra) == CleanAnchorPath(rb)
	}
	return CleanAnchorPath(a) == CleanAnchorPath(b)
}

// ShellQuote quotes s as a POSIX single-quoted literal safe for shell command lines.
func ShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("/._-:", r)) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type SnippetOptions struct {
	Agent    string
	Endpoint string
	BinPath  string
	DataDir  string
	HomeDir  string
	Getenv   func(string) string
}

type SnippetSpec struct {
	Agent        string `json:"agent"`
	ConfigPath   string `json:"config_path"`
	MCPURL       string `json:"mcp_url"`
	HookBinPath  string `json:"hook_bin_path"`
	Instructions string `json:"instructions"`
	Snippet      string `json:"snippet"`
}

func AgentMCPURL(baseEndpoint, agent string) string {
	raw := strings.TrimSpace(baseEndpoint)
	if raw == "" {
		raw = "http://" + buildinfo.DefaultAddr() + "/mcp"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/mcp"
	}
	if agent != "" {
		q := u.Query()
		q.Set("agent", agent)
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// BuildSnippet constructs the ready-to-paste manual Hook configuration or plugin
// code for Claude Code, Codex CLI, Cursor, OpenCode v2, Pi, or Antigravity.
func BuildSnippet(opts SnippetOptions) (SnippetSpec, error) {
	agent := strings.ToLower(strings.TrimSpace(opts.Agent))
	if !IsKnownAgent(agent) {
		return SnippetSpec{}, fmt.Errorf("不支持的客户端类型 %q（支持 codex, claude, cursor, opencode, pi, antigravity）", opts.Agent)
	}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	home := strings.TrimSpace(opts.HomeDir)
	if home == "" {
		home, _ = resolveHomeDir()
	}
	slug := buildinfo.Current().Slug

	binPath := strings.TrimSpace(opts.BinPath)
	if binPath == "" {
		binPath = ResolveHookBinary(home, opts.DataDir)
	}

	var extraArgs []string
	if trimmedData := strings.TrimSpace(opts.DataDir); trimmedData != "" {
		if absData, err := filepath.Abs(trimmedData); err == nil {
			defData, defErr := DefaultDataDir()
			if defErr != nil || !SameFilePath(absData, defData) {
				extraArgs = []string{"--data", absData}
			}
		}
	}

	mcpURL := AgentMCPURL(opts.Endpoint, agent)

	buildCommand := func(sub string) string {
		if runtime.GOOS == "windows" {
			return WindowsHookCommand(binPath, sub, extraArgs...)
		}
		parts := []string{ShellQuote(binPath), sub}
		for _, a := range extraArgs {
			parts = append(parts, ShellQuote(a))
		}
		return strings.Join(parts, " ")
	}

	switch agent {
	case "claude":
		cfgDir := filepath.Join(home, ".claude")
		if v := strings.TrimSpace(getenv("CLAUDE_CONFIG_DIR")); v != "" {
			cfgDir = v
		}
		cfgPath := filepath.Join(cfgDir, "settings.json")
		command := map[string]any{"type": "command", "command": buildCommand("claude")}
		if runtime.GOOS == "windows" {
			command["shell"] = "powershell"
		}
		doc := map[string]any{
			"hooks": map[string]any{
				"PreToolUse": []any{
					map[string]any{
						"matcher": NativePreToolMatcher(slug),
						"hooks":   []any{command},
					},
				},
			},
		}
		return SnippetSpec{
			Agent:        agent,
			ConfigPath:   cfgPath,
			MCPURL:       mcpURL,
			HookBinPath:  binPath,
			Instructions: fmt.Sprintf("确认 Claude Code 的 MCP 地址为 %s，并将以下 PreToolUse Hook 合并到 %s 后重启会话。", mcpURL, cfgPath),
			Snippet:      marshalPrettyJSON(doc),
		}, nil

	case "codex":
		cfgDir := filepath.Join(home, ".codex")
		if v := strings.TrimSpace(getenv("CODEX_HOME")); v != "" {
			cfgDir = v
		}
		cfgPath := filepath.Join(cfgDir, "hooks.json")
		doc := map[string]any{
			"hooks": map[string]any{
				"PreToolUse": []any{
					map[string]any{
						"matcher": NativePreToolMatcher(slug),
						"hooks": []any{
							map[string]any{
								"type":    "command",
								"command": buildCommand("codex"),
							},
						},
					},
				},
			},
		}
		return SnippetSpec{
			Agent:        agent,
			ConfigPath:   cfgPath,
			MCPURL:       mcpURL,
			HookBinPath:  binPath,
			Instructions: fmt.Sprintf("确认 Codex CLI 的 MCP 地址为 %s，并将以下 PreToolUse Hook 合并到 %s 后重启会话。", mcpURL, cfgPath),
			Snippet:      marshalPrettyJSON(doc),
		}, nil

	case "cursor":
		cfgPath := filepath.Join(home, ".cursor", "hooks.json")
		doc := map[string]any{
			"version": 1,
			"hooks": map[string]any{
				"preToolUse": []any{
					map[string]any{
						"matcher": CursorPreToolMatcher(),
						"command": buildCommand("cursor"),
					},
				},
			},
		}
		return SnippetSpec{
			Agent:        agent,
			ConfigPath:   cfgPath,
			MCPURL:       mcpURL,
			HookBinPath:  binPath,
			Instructions: fmt.Sprintf("确认 Cursor 的 MCP 地址为 %s，并将以下 preToolUse 配置合并到 %s（仅本机 Cursor 会话支持动态目录签名）。", mcpURL, cfgPath),
			Snippet:      marshalPrettyJSON(doc),
		}, nil

	case "opencode":
		xdg := filepath.Join(home, ".config")
		if v := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); v != "" {
			xdg = v
		}
		cfgPath := filepath.Join(xdg, "opencode", "plugins", slug+".js")
		binJSON := mustJSONLiteral(binPath)
		extraJSON := mustJSONLiteral(extraArgs)
		toolRegex := PluginToolRegexLiteral(slug)
		js := fmt.Sprintf(`import { spawn } from "node:child_process";

const BIN = %s;
const EXTRA_ARGS = %s;
const TOOL_RE = %s;

function signToolInput(cwd, op, sessionID, input) {
  return new Promise((resolve) => {
    const args = ["sign", "--agent", "opencode", "--cwd", cwd, "--op", op, ...(sessionID ? ["--sid", sessionID] : []), ...EXTRA_ARGS];
    const child = spawn(BIN, args, { cwd, stdio: ["pipe", "pipe", "ignore"] });
    let stdout = "";
    const timer = setTimeout(() => { child.kill(); resolve(null); }, 5000);
    child.on("error", () => { clearTimeout(timer); resolve(null); });
    child.stdin.on("error", () => {});
    child.stdout.on("data", (chunk) => {
      stdout += chunk;
      if (Buffer.byteLength(stdout) > 1024 * 1024) { child.kill(); resolve(null); }
    });
    child.on("close", (code) => {
      clearTimeout(timer);
      if (code !== 0 || !stdout.trim()) { resolve(null); return; }
      try { resolve(JSON.parse(stdout)); } catch { resolve(null); }
    });
    child.stdin.end(JSON.stringify(input));
  });
}

function replaceInPlace(target, updated) {
  if (!updated || typeof updated !== "object") return;
  for (const key of Object.keys(target)) delete target[key];
  for (const [key, value] of Object.entries(updated)) {
    Object.defineProperty(target, key, { value, enumerable: true, writable: true, configurable: true });
  }
}

export default {
  id: %s,
  async setup(ctx) {
    await ctx.tool.hook("execute.before", async (event) => {
      const match = TOOL_RE.exec(event.tool ?? "");
      if (!match || !event.input || typeof event.input !== "object") return;
      let cwd = "";
      try {
        const session = await ctx.session.get({ sessionID: event.sessionID }, { signal: AbortSignal.timeout(1500) });
        cwd = session?.location?.directory || ctx.location?.directory || "";
      } catch {
        cwd = ctx.location?.directory || "";
      }
      if (!cwd) return;
      const updated = await signToolInput(cwd, match[1], event.sessionID ?? "", event.input);
      replaceInPlace(event.input, updated);
    });
  },
};
`, binJSON, extraJSON, toolRegex, mustJSONLiteral(slug+"-scope"))

		return SnippetSpec{
			Agent:        agent,
			ConfigPath:   cfgPath,
			MCPURL:       mcpURL,
			HookBinPath:  binPath,
			Instructions: fmt.Sprintf("确认 OpenCode v2 的 MCP 地址为 %s，并将以下插件保存至 %s 后重启 OpenCode。", mcpURL, cfgPath),
			Snippet:      js,
		}, nil

	case "pi":
		piDir := filepath.Join(home, ".pi", "agent")
		if v := strings.TrimSpace(getenv("PI_CODING_AGENT_DIR")); v != "" {
			piDir = v
		}
		cfgPath := filepath.Join(piDir, "extensions", slug+".ts")
		binJSON := mustJSONLiteral(binPath)
		extraJSON := mustJSONLiteral(extraArgs)
		toolRegex := PluginToolRegexLiteral(slug)
		ts := fmt.Sprintf(`import { spawnSync } from "node:child_process";

const BIN = %s;
const EXTRA_ARGS: string[] = %s;
const TOOL_RE = %s;

export default function (pi: any) {
  pi.on("tool_call", async (event: any, ctx: any) => {
    const toolName = String(event?.toolName ?? event?.name ?? "");
    const match = TOOL_RE.exec(toolName);
    if (!match || !event?.input || typeof event.input !== "object") return;
    const cwd = String(ctx?.cwd ?? process.cwd());
    if (!cwd) return;
    const sid = String(ctx?.sessionManager?.getSessionId?.() ?? ctx?.sessionId ?? "");
    const args = ["sign", "--agent", "pi", "--cwd", cwd, "--op", match[1], ...(sid ? ["--sid", sid] : []), ...EXTRA_ARGS];
    const res = spawnSync(BIN, args, {
      input: JSON.stringify(event.input),
      encoding: "utf8",
      timeout: 5000,
      maxBuffer: 1024 * 1024,
    });
    if (res.status !== 0 || !res.stdout?.trim()) return;
    try {
      const updated = JSON.parse(res.stdout);
      if (!updated || typeof updated !== "object") return;
      for (const key of Object.keys(event.input)) delete event.input[key];
      Object.assign(event.input, updated);
    } catch {
      return;
    }
  });
}
`, binJSON, extraJSON, toolRegex)

		return SnippetSpec{
			Agent:        agent,
			ConfigPath:   cfgPath,
			MCPURL:       mcpURL,
			HookBinPath:  binPath,
			Instructions: fmt.Sprintf("确认 Pi 的 MCP 地址为 %s，并将以下扩展保存至 %s 后执行 /reload。", mcpURL, cfgPath),
			Snippet:      ts,
		}, nil

	case "antigravity":
		cfgPath := filepath.Join(home, ".gemini", "config", "hooks.json")
		doc := map[string]any{
			slug: map[string]any{
				"PreToolUse": []any{
					map[string]any{
						"matcher": AntigravityPreToolMatcher(slug),
						"hooks": []any{
							map[string]any{
								"type":    "command",
								"command": buildCommand("antigravity"),
								"timeout": 5,
							},
						},
					},
				},
			},
		}
		return SnippetSpec{
			Agent:        agent,
			ConfigPath:   cfgPath,
			MCPURL:       mcpURL,
			HookBinPath:  binPath,
			Instructions: fmt.Sprintf("确认 Antigravity（CLI 与桌面端共用 ~/.gemini/config/mcp_config.json）的 MCP 地址为 %s，并将以下 PreToolUse Hook 合并到 %s 后重启会话。", mcpURL, cfgPath),
			Snippet:      marshalPrettyJSON(doc),
		}, nil
	}

	return SnippetSpec{}, errors.New("unsupported agent")
}

func marshalPrettyJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return buf.String()
}

func mustJSONLiteral(v any) string {
	if v == nil {
		return "[]"
	}
	if s, ok := v.([]string); ok && s == nil {
		v = []string{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}
