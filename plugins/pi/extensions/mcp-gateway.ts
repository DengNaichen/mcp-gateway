import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const DEFAULT_SLUG = "mcp-gateway";
const DEFAULT_MCP_URL = "http://127.0.0.1:8788/mcp?agent=pi";
const DEFAULT_HOOK_BIN = "";
const DEFAULT_EXTRA_ARGS: string[] = [];
const TOOL_RE = /^(?:mcp__(?:plugin_[A-Za-z0-9_-]+?_)?)?(?:mcp[-_]gateway)[-_]{1,2}(discover_tools|invoke_tool)$/;

function resolveHookBinary(): string {
  const fromEnv = (process.env.GATEWAY_HOOK_BIN ?? "").trim();
  if (fromEnv && fs.existsSync(fromEnv)) return fromEnv;
  if (DEFAULT_HOOK_BIN && fs.existsSync(DEFAULT_HOOK_BIN)) return DEFAULT_HOOK_BIN;
  const hook = DEFAULT_SLUG + "-hook" + (process.platform === "win32" ? ".exe" : "");
  const homeInstalled = path.join(os.homedir(), `.${DEFAULT_SLUG}`, "bin", hook);
  if (fs.existsSync(homeInstalled)) return homeInstalled;
  return hook;
}

export default function (pi: any) {
  const channelURL = DEFAULT_SLUG.endsWith("-dev") ? process.env.GATEWAY_DEV_MCP_URL : "";
  const mcpURL = channelURL?.trim() || process.env.GATEWAY_MCP_URL?.trim() || DEFAULT_MCP_URL;

  if (typeof pi.registerMcpServer === "function") {
    try {
      pi.registerMcpServer(DEFAULT_SLUG, {
        url: mcpURL,
        exposure: "direct",
        description: "Semantic tool discovery and scoped execution via MCP Gateway",
      });
    } catch {
      // Ignore if an extension or explicit configuration already owns this server.
    }
  }

  let lastSession = "";
  let lastEtag = "";
  pi.on("before_agent_start", (event: any, ctx: any) => {
    const cwd = String(ctx?.cwd ?? process.cwd());
    const sid = String(ctx?.sessionManager?.getSessionId?.() ?? ctx?.sessionId ?? "");
    const section = `${DEFAULT_SLUG}_services`;
    const promptOptions = event?.systemPromptOptions;
    let ok = false;
    let text = "";
    let etag = "";
    try {
      const endpoint = new URL(mcpURL);
      const baseURL = endpoint.origin + endpoint.pathname.replace(/\/mcp\/?$/, "").replace(/\/$/, "");
      const args = [
        "context", "--agent", "pi", "--cwd", cwd, "--url", baseURL,
        "--event", "snapshot", ...(sid ? ["--sid", sid] : []), ...(DEFAULT_EXTRA_ARGS ?? []),
      ];
      const res = spawnSync(resolveHookBinary(), args, {
        encoding: "utf8", timeout: 1500, maxBuffer: 1024 * 1024, killSignal: "SIGKILL",
      });
      if (res.status === 0 && res.stdout) {
        const snapshot = JSON.parse(res.stdout);
        if (snapshot.ok === true && typeof snapshot.text === "string" && typeof snapshot.etag === "string") {
          ok = true;
          text = snapshot.text;
          etag = snapshot.etag;
        }
      }
    } catch {
      // A missing binary or unavailable gateway leaves the previous state untouched.
    }
    if (!ok) {
      return;
    }
    if (promptOptions && typeof promptOptions === "object") {
      if (!promptOptions.sections || typeof promptOptions.sections !== "object") {
        promptOptions.sections = {};
      }
      if (text) promptOptions.sections[section] = text;
      else delete promptOptions.sections[section];
      return;
    }
    const changed = sid !== lastSession || etag !== lastEtag;
    lastSession = sid;
    lastEtag = etag;
    if (text && changed) {
      return { message: { customType: `${DEFAULT_SLUG}-services`, content: text, display: false } };
    }
  });

  pi.on("tool_call", async (event: any, ctx: any) => {
    const toolName = String(event?.toolName ?? event?.name ?? "");
    const match = TOOL_RE.exec(toolName);
    if (!match || !event?.input || typeof event.input !== "object") return;

    const cwd = String(ctx?.cwd ?? process.cwd());
    if (!cwd) return;
    const sid = String(ctx?.sessionManager?.getSessionId?.() ?? ctx?.sessionId ?? "");
    const args = [
      "sign",
      "--agent",
      "pi",
      "--cwd",
      cwd,
      "--op",
      match[1],
      ...(sid ? ["--sid", sid] : []),
      ...(DEFAULT_EXTRA_ARGS ?? []),
    ];
    const res = spawnSync(resolveHookBinary(), args, {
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

  if (typeof pi.registerCommand === "function") {
    pi.registerCommand(DEFAULT_SLUG, {
      description: `Show ${DEFAULT_SLUG} endpoint and hook status`,
      handler: async (_args: string, ctx: any) => {
        const bin = resolveHookBinary();
        ctx?.ui?.notify?.(`${DEFAULT_SLUG}: ${mcpURL} (hook: ${bin})`, "info");
      },
    });
  }
}
