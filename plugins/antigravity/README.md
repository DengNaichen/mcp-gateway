# MCP Gateway Antigravity Plugin

Official Google Antigravity plugin (shared across `agy` CLI and Antigravity 2.0 / IDE Desktop via `~/.gemini/config/plugins/`).

## Included Components

- **MCP Config** ([mcp_config.json](mcp_config.json)): Connects to `http://127.0.0.1:8788/mcp?agent=antigravity`.
- **Lifecycle Hooks** ([hooks.json](hooks.json)): Runs `PreToolUse` via [run-gateway-hook](scripts/run-gateway-hook) to inject `_gw_ctx*` with `decision: "allow"` + `overwrite`, and runs `SessionStart` / `PreInvocation` to inject available repository services into context.
- **Rules** ([rules/AGENTS.md](rules/AGENTS.md)) & **Skill** ([skills/mcp-gateway/SKILL.md](skills/mcp-gateway/SKILL.md)).

## Recommended Setup

Use the **MCP Gateway** desktop app (`连接客户端` → `安装插件`) or `mgw plugin install -client antigravity` so the active Stable/Dev endpoint and hook binary are wired automatically.

## Manual Installation

```sh
agy plugin validate --strict ./plugins/antigravity
agy plugin install ./plugins/antigravity
```
