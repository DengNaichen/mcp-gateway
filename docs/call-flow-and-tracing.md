# MCP 调用链路与追踪边界

本文档梳理一次完整的 MCP 调用从宿主 Hook 到上游执行的端到端时序，列出两个 MCP 元工具的出入参边界，并对照当前 `tooltrace` 实现明确哪些环节已进入追踪、哪些落在网关外，以及下一阶段值得补齐的追踪缺口。

相关文档：[系统架构总览](architecture.md)、[工具路由策略](routing.md)、[调用追踪与审计日志拆分](../prototypes/observability-split/observability_split_design.md)。

## 1. 端到端调用时序

```mermaid
sequenceDiagram
    autonumber
    participant Agent as Agent / 宿主客户端
    participant Hook as gateway-hook
    participant GW as Gateway (MCP 边界 + Policy)
    participant Route as Routing (BM25 + 路由模型)
    participant Up as 上游服务 (MCP/HTTP/CLI)

    rect rgb(245, 247, 250)
    Note over Agent,GW: 阶段 0：会话或回合前（当前不进入 Trace）
    Agent->>Hook: SessionStart / UserPromptSubmit / PreInvocation
    Hook->>GW: GET /api/catalog/services (cwd + ETag)
    GW-->>Hook: 当前仓库已授权 services 摘要
    Hook-->>Agent: 注入可用服务列表到上下文
    end

    rect rgb(245, 240, 255)
    Note over Agent,Route: 阶段 1：discover_tools（Trace Root Span #1）
    Agent->>Hook: PreToolUse: discover_tools(intent, context?, services?)
    Hook-->>Agent: 注入签名的 _gw_ctx*（repo / session / turn / call_id）
    Agent->>GW: MCP tools/call discover_tools
    GW->>GW: ensureMCPCallScope 验签剥离 _gw_ctx* + decodeMCPArgs 严格解码
    GW->>GW: CheckExecutionScope + Policy 过滤得到 eligible 工具集
    alt 默认本地路由
        GW->>Route: [span: routing.bm25] BM25F 排序并最多返回 max_tools 个工具
    else GATEWAY_ROUTING=hierarchical,bm25,refine
        alt 未传 services 且 eligible 跨 >=2 个服务
            GW->>Route: [span: routing.select_services] 路由模型选服务 (<=3)
        end
        alt len(eligible) > 30
            GW->>Route: [span: routing.bm25] 本地 BM25F + Snowball 召回 Top 30（0 命中回退全量）
        end
        GW->>Route: [span: routing.score_tools] 路由模型逐工具打分 (>=0.5, Top 8)
        GW->>Route: [span: routing.refine] 幸存工具与 none 竞争精选
    end
    GW-->>Agent: 精简 mcpDiscoverResult（含完整 input_schema；遥测与 trace 写入 SQLite）
    end

    rect rgb(240, 252, 245)
    Note over Agent,Up: 阶段 2：invoke_tool（Trace Root Span #2）
    Agent->>Hook: PreToolUse: invoke_tool(tool_id, arguments, approval_id?)
    Hook-->>Agent: 注入 _gw_ctx*
    Agent->>GW: MCP tools/call invoke_tool（Header 带 X-Gateway-Actor / Skill）
    GW->>GW: 验签剥离 -> decodeMCPArgs 严格解码 -> Policy 与 Schema 校验
    alt 命中审批策略且无 approval_id
        GW-->>Agent: status=approval_required + approval(approval_id, expires_in, message)
        Note over Agent,GW: 人工批准后，带完全相同的 arguments + approval_id 再次 invoke_tool
    else 允许执行或审批已通过
        GW->>Up: [span: upstream.call] 执行上游工具
        Up-->>GW: 原始响应 -> RedactResponse 脱敏
        GW-->>Agent: 精简 data 载荷（审计日志 + trace 写入 SQLite）
    end
    end
```

### 各阶段说明

1. **阶段 0：服务目录注入（[`cmd/gateway-hook/lifecycle.go`](../cmd/gateway-hook/lifecycle.go)）**。宿主在 `SessionStart`、Claude/Codex 的 `UserPromptSubmit` 或 Antigravity 的 `PreInvocation` 触发 Hook。`gateway-hook` 携带当前 `cwd` 请求 `GET /api/catalog/services`（带 ETag 缓存，超时 1200 ms），仅在内容变化时将当前仓库已授权的服务 ID 列表注入 Agent 上下文。主模型在 `discover_tools` 中直接传入 `services` 时，后续路由会跳过 `SelectServices`。
2. **阶段 1：`discover_tools`（[`internal/api/mcp.go`](../internal/api/mcp.go)、[`internal/gateway/discovery.go`](../internal/gateway/discovery.go)、[`internal/routing/discovery.go`](../internal/routing/discovery.go)）**。默认使用本地 BM25F。小候选集全部返回，词法命中排在前面。超过上限时只返回命中项，零命中返回 `no_match`。本地 `routing.bm25` 的 `gateway.bm25_top_k` 为 `max_tools`，`gateway.bm25_fallback` 表示补入了小候选集中的未命中项。显式设置 `GATEWAY_ROUTING=hierarchical,bm25,refine` 才执行以下模型流程：
   - 仅当调用方未传 `services` 且候选覆盖至少 2 个服务时，调用 `SelectServices`（最多保留 3 个服务）。
   - 当过滤后的 `eligible` 工具数大于 `30` 时，[`internal/routing/bm25.go`](../internal/routing/bm25.go) 按工具名/ID、标签、服务 ID、描述及两层 `InputSchema` 属性名本地召回 Top `30`（英文走 Snowball/Porter2 词干，中日韩走 unigram+bigram）；若无区分性命中则回退全量候选。
   - `SelectTools` 逐工具打分（阈值 `0.5`，最多取 `8` 个），再由 `refineSelection` 与 `none` 竞争概率分布产出最终列表，并直接附带每个命中工具的完整 `input_schema` 与 `example`。
3. **阶段 2：`invoke_tool`（[`internal/gateway/execute.go`](../internal/gateway/execute.go)）**。验签、严格解码、策略鉴权与参数 Schema 校验全部通过后才发出上游调用。命中审批规则时先返回审批挑战，待人工批准后带原参数与 `approval_id` 重试；上游响应在返回前先经 `RedactResponse` 脱敏。

## 2. MCP 出入参边界

面向 Agent 的 `/mcp` 固定只暴露 `discover_tools` 和 `invoke_tool` 两个元工具，并与面向控制台/CLI 的 `/api/*` 控制面 DTO 保持严格隔离。该边界由 [`scripts/check-mcp-boundaries.go`](../scripts/check-mcp-boundaries.go) 在 `check-foundation.py`（pre-push 与 CI）中通过 `go/types` 强制检查。

| 工具 | MCP 入参（严格解码，未知字段报错） | 传输层 Header / 保留字段 | MCP 出参（[`mcp_presentation.go`](../internal/api/mcp_presentation.go)） |
| --- | --- | --- | --- |
| `discover_tools` | `intent`（必填）、`context`、`services` | `_gw_ctx*`（Hook 注入，服务端剥离）；`X-Gateway-Actor`、`X-Gateway-Agent` | `status`、`tools[]`（`tool_id`、`service`、`description`、`read_only`、`needs_approval?`、`input_schema`、`example?`），非 `selected` 时附带 `message` / `question` |
| `invoke_tool` | `tool_id`（必填）、`arguments`（必填）、`approval_id` | 同上，另支持 `X-Gateway-Skill` | 正常执行：`{"data": ...}`；需审批：`{"status": ..., "approval": {"approval_id", "expires_in", "message"}}` |

关键约束：

- 在 Decisions 精选评测中 `discover_tools` 绝大多数情况下只返回 1 到 2 个工具（见 [工具上下文测量](tool-context-measurement.md)），直接附带完整 `input_schema` 比拆成 `summary_only` + `get_tool_schema` 多走一轮模型推理更快也更省总成本，因此 MCP 侧不再暴露 `summary_only` 参数与 `get_tool_schema` 工具。控制面仍保留 `POST /api/discover`（含 `summary_only`）和 `GET /api/tools/{id}/schema` 供桌面端、`gatewayctl` 与路由评测使用。
- `actor`、`skill_id` 不出现在 MCP 工具 Schema 中，统一由 HTTP Header 传递；`invoke_tool` 不暴露 `fields` 参数（`/api/invoke` 和 `gatewayctl -fields` 保留）。
- 因为 Hook 需要在 `arguments` 顶层注入 `_gw_ctx*`，JSON Schema 保留 `additionalProperties: true`，但 [`internal/api/mcp.go`](../internal/api/mcp.go) 在验签剥离 `_gw_ctx*` 后通过 `decodeMCPArgs` 启用 `DisallowUnknownFields()`，防止未知字段或错位参数被静默丢弃。
- `discover_tools` 声明了 `ReadOnlyHint: true` 和 `IdempotentHint: true`。
- 内部遥测（`id`、`model`、`servers`、`eligible`、`duration_ms`、`prompt_tokens`、`output_tokens`、`scope`）与注册表元数据（`adapter`、`revision`、`http`、`output_schema`、`reason`）只留在 `/api/*` 响应和 SQLite 活动日志中，不占用 Agent 上下文。

## 3. 当前 Trace 模型与可观测性映射

追踪采集位于 [`internal/tooltrace/trace.go`](../internal/tooltrace/trace.go)，网关入口装配位于 [`internal/gateway/tool_trace.go`](../internal/gateway/tool_trace.go) 和 [`internal/api/mcp_tracking.go`](../internal/api/mcp_tracking.go)，路由子 span 位于 [`internal/routing/trace.go`](../internal/routing/trace.go)。

### 回合归组与 Span 结构

- **归组键（`trace.group`）**：优先用验签后的 `turn` ID（按 `actor + agent + session + turn` 哈希），缺失时退回 W3C `traceparent`（HTTP Header 或 MCP `params._meta.traceparent`）；两者都缺失的请求保留在审计日志中，不伪造回合。
- **单次请求快照**：每次元工具调用生成一个 Root Span，连同子 Steps 序列化到 SQLite `activity.detail.trace`，同时在配置 `OTEL_EXPORTER_OTLP_*` 时异步导出到 OTLP/HTTP。

| 环节 | 是否进入 Trace | Span 名称 | 当前记录的主要属性 |
| --- | --- | --- | --- |
| 阶段 0：`GET /api/catalog/services` | 否 | — | 仅走普通 HTTP 与本地 ETag 缓存 |
| Hook `PreToolUse` / Agent 推理 / 人工审批等待 | 否（瀑布图记为「网关外时间」） | — | 由相邻 Root Span 时间间隔计算（超过 300 ms 渲染为斜纹条并默认压缩） |
| `discover_tools` 整体 | 是（Root） | `discover_tools` | `gen_ai.tool.name`、`gateway.agent`、`gen_ai.tool.call.id`、`gateway.outcome` |
| 服务筛选 | 是（Child） | `routing.select_services` | `gateway.candidates`、`gateway.selected`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens` |
| BM25 召回 | 是（Child） | `routing.bm25` | `gateway.candidates`、`gateway.selected`、`gateway.bm25_top_k`、`gateway.bm25_fallback` |
| 工具打分 | 是（Child） | `routing.score_tools` | `gateway.candidates`、`gateway.selected`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens` |
| 精选竞争 | 是（Child） | `routing.refine` | `gateway.candidates`、`gateway.selected`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens` |
| `invoke_tool` 整体 | 是（Root） | `invoke_tool` | `gen_ai.tool.name`、`gateway.agent`、`gen_ai.tool.call.id`、`gateway.outcome` |
| 上游执行 | 是（Child） | `upstream.call` | `gateway.service`、`gateway.protocol`、`gen_ai.tool.name` |
| 边界被拒（Scope 失败 / 解码失败） | 是（Root，无 Child） | 原元工具名 | 通过 `RecordRejectedTool` 写入 `error` 状态与脱敏错误码 |

注：通过控制面 `GET /api/tools/{id}/schema`（如 `gatewayctl schema`）发起的查询仍会记录 `get_tool_schema` Root Span（`kind=schema`），供历史记录与 CLI 追踪兼容。

## 4. 已知 Trace 缺口与微调清单

现有 `tooltrace` 数据结构（按 Turn 聚合 + Root/Steps 瀑布图 + 压缩网关外时间）与上述两步链路一致，不需要推翻重写。对照最新代码，需要补齐的增量点集中在四个具体位置：

1. **桌面端补齐 `routing.bm25` 展示**。TUI（[`cmd/gatewayctl/tui/vm_traces.go`](../cmd/gatewayctl/tui/vm_traces.go)）已映射 `routing.bm25`，但桌面端（[`cmd/gateway-desktop/ui_traces.go`](../cmd/gateway-desktop/ui_traces.go)）的 `traceSpanName` 尚未加入 `routing.bm25`，且步骤抽屉未展示 `gateway.bm25_fallback`（0 命中回退全量）和 `gateway.bm25_top_k`。
2. **`discover_tools` 补充路由决策上下文属性**。当前瀑布图里缺省 `routing.select_services` 或 `routing.bm25` 时，无法区分原因（例如：调用方传了 `services`、仓库只授权了单个服务、还是 `eligible <= 30`）。建议在 `discover_tools` Root Span 上补充 `gateway.services_hint` 和 `gateway.eligible` 两个不含敏感值的属性，并在桌面端/TUI 抽屉展示。
3. **失败请求记录拦截阶段与字段名（不含值）**。随着 `decodeMCPArgs` 开启严格解码，一次调用在到达 `upstream.call` 前要经过 `scope`、`decode`、`policy`、`schema`、`approval` 五道门。建议在被拒请求上记录稳定的 `gateway.reject_stage`（参数解码或 Schema 校验失败时附带字段名/路径，不记录参数值），让排障无需反推。
4. **保持阶段 0 不进入 Turn 瀑布图**。`GET /api/catalog/services` 发生在会话启动或用户输入前，很多普通对话并不会调用网关，将其写入 Trace 会产生大量噪音。Hook 服务注入是否生效，通过第 2 点的 `gateway.services_hint` 命中率即可直接验证。
