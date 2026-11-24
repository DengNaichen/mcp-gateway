---
name: mcp-gateway
description: Discover, inspect, and invoke external tools routed through MCP Gateway (`discover_tools`, `get_tool_schema`, `invoke_tool`) or `gatewayctl`. Also use `read_reference` for task-relevant Markdown guidance. Activate for Gateway-managed integrations or reference packs.
---

# MCP Gateway

Use MCP Gateway to find external tools and read reference material relevant to the current task.

## Read Reference Material

Call `read_reference` without arguments to list visible packs. Set `pack` to open its entry, then add a pack-relative Markdown `path` to follow a relevant link. For a long document, pass the returned `next_offset` as `offset` to continue reading. The same flow is available through `gatewayctl ref list` and `gatewayctl ref read [pack] [path]`.

## Standard Workflow

1. **Discover tools for the current sub-task**:
   Call `discover_tools` with a concise natural-language `intent` describing what you need right now.
   - Pass `services: ["<service-id>"]` when you already know the target service (for example `["github"]` or `["gitlab"]`).
   - Pass `context` with known identifiers or previous attempts when narrowing results.
   - Pass `summary_only: true` first if you only want lightweight summaries and tool IDs.
   - Re-run `discover_tools` whenever your task shifts to a different capability.

2. **Inspect schema when needed**:
   If you used `summary_only: true` or need the full JSON Schema, call `get_tool_schema` with the exact `tool_id` returned by `discover_tools`.

3. **Invoke with exact schema and optional projection**:
   Call `invoke_tool` with:
   - `tool_id`: exact ID from `discover_tools`
   - `arguments`: JSON object strictly matching the tool's `input_schema`
   - `fields`: optional dot-path array (such as `["logs.timestamp", "logs.message"]`) to keep large responses compact

## Scope, Safety, and Error Handling

- **Never fabricate or alter `_gw_ctx` / `_gw_ctx_*` fields**: The official plugin hook or extension automatically signs and attaches workspace provenance before execution.
- **403 `scope_required`**: The client needs to sign the workspace context. After a Gateway upgrade, run `gatewayctl plugin check` to check the installed client plugin. For an unbound workspace, report the active repository and agent.
- **404 `reference_not_found`**: The reference is unavailable in this context. Use the visible pack list and links from its entry.
- **403 read-only (`RO`) / `allow_write` denial**: Do not retry write operations in a read-only scope; report the boundary clearly.
- **Transient upstream errors**: Follow any `retry_after_seconds` guidance in structured tool errors instead of tight retry loops.

## Terminal / Script Alternative (`gatewayctl`)

When working inside shell pipelines or inspecting outputs offline, `gatewayctl` exposes the same flow as JSON on stdout:

```sh
gatewayctl list
gatewayctl -summary search "inspect recent error logs"
gatewayctl schema observability.search_error_logs
gatewayctl -args '{"service":"billing","minutes":10}' -fields 'logs.timestamp,logs.message' call observability.search_error_logs
```
