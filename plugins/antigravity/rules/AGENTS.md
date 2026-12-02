---
description: Route external service and API capability lookups through MCP Gateway's discover_tools and invoke_tool workflow.
trigger: model_decision
---

# MCP Gateway Workflow

When a task requires external services, observability logs, issue/CI APIs, or upstream MCP tools managed by MCP Gateway:

1. Check the injected repository services list first. When a service matches, pass `services: ["<id>"]` to `discover_tools`. Use concise English keywords in `intent`, or Chinese keywords for tools described in Chinese. `discover_tools` returns the matched tool IDs with their full `input_schema`.
2. Call `invoke_tool` with arguments matching `input_schema`.
3. Never synthesize `_gw_ctx` / `_gw_ctx_*` scope tokens; the plugin `PreToolUse` hook signs workspace context automatically.
4. If Gateway returns `scope_required` or a read-only (`RO`) scope error, explain to the user which repository needs binding in MCP Gateway (`仓库绑定`).
