---
description: Use MCP Gateway for external tools and task-relevant Markdown reference material.
trigger: model_decision
---

# MCP Gateway Workflow

For task-relevant guidance, call `read_reference` without a pack to list available packs. Open a pack entry, follow relevant pack-relative Markdown links, and pass `next_offset` as `offset` to continue a page.

When a task requires external services, observability logs, issue/CI APIs, or upstream MCP tools managed by MCP Gateway:

1. Call `discover_tools` with a clear `intent` (and optional `services` / `context`) before calling `invoke_tool`.
2. Call `get_tool_schema` if you used `summary_only: true` or need full parameter validation.
3. Call `invoke_tool` with arguments matching `input_schema` and optional `fields` projections for large payloads.
4. Never synthesize `_gw_ctx` / `_gw_ctx_*` scope tokens; the plugin `PreToolUse` hook signs workspace context automatically.
5. If Gateway returns `scope_required` after an upgrade, run `gatewayctl plugin check` to check the client plugin. For repository binding or read-only (`RO`) errors, report the active repository and the required access.
