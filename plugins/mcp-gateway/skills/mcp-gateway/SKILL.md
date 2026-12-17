---
name: mcp-gateway
description: Discover and invoke external tools routed through MCP Gateway (`discover_tools`, `invoke_tool`) or `mgw`. Use whenever the task needs external services, SaaS APIs, GitLab/GitHub/Observability tools, or Gateway-managed MCP integrations.
---

# MCP Gateway

Use MCP Gateway as a two-step discovery-then-execution gateway rather than guessing tool names or invoking downstream APIs blindly.

## Standard Workflow

1. **Discover tools for the current sub-task**:
   Check the injected repository services list first when available. Call `discover_tools` with concise English keywords in `intent`, or Chinese keywords for tools described in Chinese. `discover_tools` returns matched tool IDs together with their full `input_schema`.
   - Pass `services: ["<service-id>"]` when a listed service matches the task or you already know the target service (for example `["github"]` or `["gitlab"]`).
   - Pass `context` with known identifiers or previous attempts when narrowing results.
   - Re-run `discover_tools` whenever your task shifts to a different capability.

2. **Invoke with exact schema**:
   Call `invoke_tool` with:
   - `tool_id`: exact ID from `discover_tools`
   - `arguments`: JSON object strictly matching the tool's `input_schema`

## Scope, Safety, and Error Handling

- **Never fabricate or alter `_gw_ctx` / `_gw_ctx_*` fields**: The official plugin hook or extension automatically signs and attaches workspace provenance before execution.
- **403 `scope_required` / unbound repository**: When Gateway enforces repository isolation, the active working directory must be bound to services in the MCP Gateway desktop app (`仓库绑定`) or allowed under global defaults. Stop and inform the user which repository and agent need access rather than attempting workarounds.
- **403 read-only (`RO`) / `allow_write` denial**: Do not retry write operations in a read-only scope; report the boundary clearly.
- **Transient upstream errors**: Follow any `retry_after_seconds` guidance in structured tool errors instead of tight retry loops.

## Terminal / Script Alternative (`mgw`)

When working inside shell pipelines or inspecting outputs offline, `mgw` exposes the same flow as JSON on stdout:

```sh
mgw list
mgw search "inspect recent error logs"
mgw schema observability.search_error_logs
mgw -args '{"service":"billing","minutes":10}' -fields 'logs.timestamp,logs.message' call observability.search_error_logs
```

If your shell cannot find `mgw`, run `~/.mcp-gateway/bin/mgw` on macOS/Linux. On Windows, open a new terminal to pick up the installer’s user PATH change, or run `mgw.exe` from the app install directory (by default `%LOCALAPPDATA%\Programs\MCP Gateway`). For Dev, use `mgw-dev.exe` from the MCP Gateway Dev install directory.
