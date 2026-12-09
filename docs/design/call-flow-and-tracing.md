# MCP 调用链路与追踪边界

本文档说明一次 MCP 调用从宿主 Hook 到上游执行的端到端时序，明确两个 MCP 元工具的出入参边界，并对照 `core/tooltrace` 的实际实现列出各环节记录的 Span 与属性。

相关文档：[系统架构总览](architecture.md)、[工具路由策略](routing.md)、[安全模型与信任边界](security-model.md)。

## 1. 端到端调用时序

```mermaid
sequenceDiagram
    autonumber
    participant Agent as Agent / 宿主客户端
    participant Hook as gateway-hook
    participant GW as Gateway (MCP 边界与编排)
    participant Gov as governance (策略、Skill 准入、审批)
    participant Route as Routing (BM25F / 路由模型)
    participant Up as 上游服务 (MCP/HTTP/CLI)

    rect rgb(245, 247, 250)
    Note over Agent,GW: 阶段 0：会话或回合前（不进入 Trace）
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
    GW->>GW: CheckExecutionScope
    GW->>Gov: 评估 Skill 准入及策略规则，过滤得到 eligible 工具集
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
    Agent->>GW: MCP tools/call invoke_tool（Header 可带 X-Gateway-Skill）
    GW->>GW: 验签剥离 + decodeMCPArgs 严格解码
    GW->>Gov: 评估 Skill 准入及策略规则
    opt 携带 approval_id 重试
        GW->>Gov: 持 publicationConfigMu 读锁复检，批准且仍允许时领取租约
    end
    GW->>GW: 校验工具参数
    alt 命中审批策略且无 approval_id
        GW->>Gov: 创建或复用审批单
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

1. **阶段 0：服务目录注入（[`cmd/gateway-hook/lifecycle.go`](../../cmd/gateway-hook/lifecycle.go)）**。宿主在 `SessionStart`、Claude/Codex 的 `UserPromptSubmit` 或 Antigravity 的 `PreInvocation` 触发 Hook。`gateway-hook` 携带当前 `cwd` 请求 `GET /api/catalog/services`（带 ETag 缓存，超时 1200 ms），仅在内容变化时将当前仓库已授权的服务 ID 列表注入 Agent 上下文。主模型在 `discover_tools` 中传入 `services` 时，后续路由会跳过 `SelectServices`。
2. **阶段 1：`discover_tools`（[`core/mcpserver/mcp.go`](../../core/mcpserver/mcp.go)、[`core/discovery.go`](../../core/discovery.go)、[`core/routing/discovery.go`](../../core/routing/discovery.go)）**。默认在进程内执行本地 BM25F：工具名或 ID 精确命中优先。其余命中须覆盖能力对象，动作与对象同时命中排在前面。小目录可在已有命中、仅对已知服务发出宽泛请求，或意图缺少可识别的通用动作时补齐。显式动作的能力对象缺失时返回 `no_match`。本地 `routing.bm25` 的 `gateway.bm25_top_k` 记录 `max_tools`，`gateway.bm25_fallback` 标记是否补入了小候选集中的未命中项。显式设置 `GATEWAY_ROUTING=hierarchical,bm25,refine` 时执行模型路由：
   - 未传 `services` 且候选覆盖至少 2 个服务时，调用 `SelectServices`（最多保留 3 个服务）。
   - 过滤后的 `eligible` 工具数超过 `30` 时，[`core/routing/bm25.go`](../../core/routing/bm25.go) 按工具名/ID、标签、服务 ID、描述与两层 `InputSchema` 属性名召回 Top `30`（英文走 Snowball/Porter2 词干，中日韩走 unigram 与 bigram）；无区分性命中时回退全量候选。
   - `SelectTools` 逐工具打分（阈值 `0.5`，最多取 `8` 个），再由 `refineSelection` 与 `none` 竞争概率分布产出最终结果，并直接附带每个命中工具的完整 `input_schema` 与 `example`。
3. **阶段 2：`invoke_tool`（[`core/invoke.go`](../../core/invoke.go)）**。验签、严格解码、身份/Skill/策略/作用域鉴权及参数校验全部通过后才发出上游调用。命中审批规则时返回审批挑战，待人工批准后带原参数与 `approval_id` 重试。Core 在重试时复检策略和请求绑定，由[审批后端](../../core/approval/backend.go)原子领取执行租约，执行结束后将审批标为已消费。上游响应在返回前先经 `remote.RedactResponse` 脱敏。

## 2. MCP 出入参边界

面向 Agent 的 `/mcp` 固定只暴露 `discover_tools` 和 `invoke_tool` 两个元工具，与面向桌面端和 CLI 的 `/api/*` 控制面 DTO 保持严格隔离。该边界由 [`scripts/check-mcp-boundaries.go`](../../scripts/check-mcp-boundaries.go) 在 `scripts/check-foundation.py` 中通过 `go/types` 静态强制检查。宿主的 HTTP 限制和日志配置可传给 Handler。传输方式固定为无状态 JSON。

| 工具 | MCP 入参（严格解码，未知字段报错） | 传输层 Header / 保留字段 | MCP 出参（[`mcp_presentation.go`](../../core/mcpserver/mcp_presentation.go)） |
| --- | --- | --- | --- |
| `discover_tools` | `intent`（必填）、`context`、`services` | `_gw_ctx*`（Hook 注入，服务端剥离）；`X-Gateway-Agent`、`X-Gateway-Skill` | `status`、`tools[]`（`tool_id`、`service`、`description`、`read_only`、`needs_approval?`、`input_schema?`、`example?`）；非 `selected` 时附带 `message` 或 `question` |
| `invoke_tool` | `tool_id`（必填）、`arguments`（必填）、`approval_id` | 同上 | 正常执行：`{"data": ...}`；需审批：`{"status": ..., "approval": {"approval_id", "expires_in", "message"}}` |

关键约束：

- 历史基准（[工具上下文测量](../../evals/context/tool-context-measurement.md)）显示路由后绝大多数调用只返回 1 到 2 个工具。MCP 的 `discover_tools` 与控制面的 `POST /api/discover` 都在命中项中直接附带完整的 `input_schema`，省去单独查询 Schema 的一轮交互。`mgw schema` 可通过 `GET /api/tools/{id}/schema` 直接读取已知工具的定义。
- `skill_id` 通过 `X-Gateway-Skill` Header 声明；`invoke_tool` 不暴露 `fields` 参数（`/api/invoke` 和 `mgw -fields` 保留）。
- 因为 Hook 需要在 `arguments` 顶层注入 `_gw_ctx*`，JSON Schema 保留 `additionalProperties: true`。[`core/mcpserver/mcp.go`](../../core/mcpserver/mcp.go) 在验签剥离 `_gw_ctx*` 后通过 `decodeMCPArgs` 启用 `DisallowUnknownFields()`，拒绝未知字段或错位参数。
- `discover_tools` 声明了 `ReadOnlyHint: true` 和 `IdempotentHint: true`。
- 默认情况下，非 Gemini 客户端的 `invoke_tool` 不发送工具标注，不改变各自客户端原有的确认策略；对于通过 `?agent=gemini` 连接的 Gemini for Mac，两个元工具默认额外返回 `destructiveHint: false` 以避免每次调用前在客户端重复弹窗确认（设置 `GATEWAY_MCP_NON_DESTRUCTIVE_HINT=0` 可关闭 Gemini 的默认提示，设置 `GATEWAY_MCP_NON_DESTRUCTIVE_HINT=1` 则对所有 MCP 客户端启用）。无论是否发送该提示，`invoke_tool` 仍能调用已授权的写工具，网关仍执行原有授权和审批检查。
- 内部遥测（`id`、`model`、`servers`、`eligible`、`duration_ms`、`prompt_tokens`、`output_tokens`、`scope`）与注册表元数据（`adapter`、`revision`、`http`、`output_schema`、`reason`）只留在 `/api/*` 响应和 SQLite 活动日志中，不进入 Agent 上下文。
- 元工具调用失败时，`toolError` 按 MCP 规范返回 `isError: true` 的工具结果，正文与 `StructuredContent` 均包含 HTTP 等价的 `status`、脱敏错误消息、错误 `code` 与可选 `retry_after_seconds`。MCP 参数校验失败时返回稳定错误码和公开诊断。Schema 诊断只投影显式声明的属性名和约束关键字，原始值及枚举候选不进入客户端错误。

## 3. 当前 Trace 模型与可观测性映射

追踪采集在 [`core/tooltrace/trace.go`](../../core/tooltrace/trace.go)，网关入口装配在 [`core/audit.go`](../../core/audit.go) 和 [`internal/api/mcp_tracking.go`](../../internal/api/mcp_tracking.go)，路由子 Span 在 [`core/routing/trace.go`](../../core/routing/trace.go)，前端瀑布图聚合位于桌面端 [`cmd/gateway-desktop/frontend/src/pages/traces/model.ts`](../../cmd/gateway-desktop/frontend/src/pages/traces/model.ts)。

### 回合归组与 Span 结构

SDK 的 Event.ID 与对应调用结果使用同一个 UUID；TraceID 用于关联同一条分布式链路上的多个调用。

- **归组键（`trace.group`）**。根 Span 的 `gateway.group_source` 记录 `host_turn` 或 `traceparent`。优先取已验签 Scope 凭证中的宿主 `turn` ID，按 `turn + agent + session + turn` 求 SHA-256；缺失时回退到远端 W3C `traceparent`（HTTP Header 或 MCP `params._meta.traceparent`），按 `trace + trace_id` 求 SHA-256。两者都缺失的请求保留在审计日志中，不伪造回合，避免未签名请求拼入他人回合。
- **Antigravity 回合标识**。工具 Hook 用 `stepIdx` 在 `transcriptPath` 指向的当前会话记录中查找前一条用户消息，以其步骤编号和创建时间作为签名凭证的 `turn`，并签入 `toolCall.id`。查找限于文件末尾 2 MiB，只使用步骤元数据。无法定位用户消息时仍按通用归组规则处理。
- **结构化审计字段**。失败详情记录 `error_class`，有稳定错误码时记录 `error_code`。调用详情用 `phase` 和 `dispatched` 区分校验、凭据、审批、连接准备与执行。HTTP 状态或 MCP JSON-RPC 错误码分别记录在 `upstream_status` 和 `upstream_status_protocol`。Schema 校验只保存已声明路径及约束关键字（`validation`）。已知工具版本记录为 `revision`。带已验签会话或回合的调用可用 `args_digest` 比较短时间内的实参是否相同，审计详情不保存实参值、原始下游错误正文或响应正文。
- **发现详情**。`services` 记录调用方指定的服务。`servers` 记录分层路由选出的服务。`tools` 保存日志界面所需的名称、ID、匹配理由及版本等摘要字段。MCP 和 REST 发现响应仍提供完整输入 Schema。
- **服务故障标记（`detail.service_failure`）**。失败的调用事件保存布尔标记，供控制面判定服务就绪。网关侧拒绝、下游 MCP 正常返回的业务错误（`isError: true`，映射为 `422 tool_execution_error`，脱敏后透传给调用方但审计不落盘原文）、下游 HTTP `4xx` 业务/权限拒绝（`tool_rejected` / `tool_permission_denied`）及 MCP `-32602` 均记为 `false`；上游鉴权失效（`401 tool_auth_failed`）、工具缺失（`-32601 tool_missing`）以及传输/超时/限流/`5xx` 故障记为 `true`。旧事件缺少标记时，后端用失败的 `upstream.call` span 识别仍可判断的服务故障。事件错误描述用于展示。
- **历史补写**。升级后的首次启动会用本地 Antigravity 会话里的工具计划，按时间、工具和目标匹配旧调用。只有能唯一确定回合的记录才补写 `trace.group`。有匹配时先在数据目录创建 SQLite 备份，再通过同一事务写入分组键和完成标记，随后加载审计记录。补写失败时网关继续启动，并在下次启动重试。
- **单次请求快照与导出**。每次元工具调用生成一个 Root Span，连同按开始时间排序的子 Steps 写入 SQLite `activity.detail.trace`。配置 `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` 或 `OTEL_EXPORTER_OTLP_ENDPOINT` 时，通过 OTLP/HTTP 异步批量导出。
- **属性白名单**。本地快照处理器 `localSpans` 仅保留以下安全属性键：`gateway.outcome`、`gateway.candidates`、`gateway.selected`、`gateway.service`、`gateway.protocol`、`gateway.agent`、`gateway.group_source`、`gateway.phase`、`gateway.dispatched`、`gateway.bm25_top_k`、`gateway.bm25_fallback`、`gateway.attempts`、`gateway.retries`、`gateway.retry_wait_ms`、`gateway.retry_outcome`、`gen_ai.tool.name`、`gen_ai.tool.call.id`、`gen_ai.request.model`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens`。

| 环节 | 是否进入 Trace | Span 名称 | 当前记录的主要属性 |
| --- | --- | --- | --- |
| 阶段 0：`GET /api/catalog/services` | 否 | 无 | 普通 HTTP 与本地 ETag 缓存，不混入回合瀑布图 |
| Hook `PreToolUse` / Agent 推理 / 人工审批等待 | 否（瀑布图显示为网关外时间） | 无 | 由相邻 Root Span 时间间隔计算（超过 300 ms 渲染为斜纹条并默认压缩） |
| `discover_tools` 整体 | 是（Root） | `discover_tools` | `gen_ai.tool.name`、`gateway.agent`、`gen_ai.tool.call.id`、`gateway.outcome` |
| 服务筛选 | 是（Child） | `routing.select_services` | `gateway.candidates`、`gateway.selected`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens` |
| BM25F 排序或召回 | 是（Child） | `routing.bm25` | `gateway.candidates`、`gateway.selected`、`gateway.bm25_top_k`、`gateway.bm25_fallback` |
| 工具打分 | 是（Child） | `routing.score_tools` | `gateway.candidates`、`gateway.selected`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens` |
| 精选竞争 | 是（Child） | `routing.refine` | `gateway.candidates`、`gateway.selected`、`gen_ai.usage.input_tokens`、`gen_ai.usage.output_tokens` |
| `invoke_tool` 整体 | 是（Root） | `invoke_tool` | `gen_ai.tool.name`、`gateway.agent`、`gen_ai.tool.call.id`、`gateway.outcome` |
| 上游执行 | 是（Child） | `upstream.call` | `gateway.service`、`gateway.protocol`、`gen_ai.tool.name` |
| 传输边界被拒（Scope 失败或参数解码失败） | 是（Root，无 Child） | 原元工具名 | 通过 `RecordRejectedTool` 写入 `error` 状态；`invoke_tool` 仅持久化稳定错误码 |

桌面端 `frontend/src/pages/traces/model.ts` 与终端控制台 `vm_traces.go` 均识别上述全部 Span（含 `routing.bm25`），并将 `discover`、`schema`、`invoke` 三类事件按 `trace.group` 聚合为回合，再由 `internal/tracetask` 按「找工具」意图与执行服务切成任务逐条展示。通过控制面 `GET /api/tools/{id}/schema`（如 `mgw schema`）发起的查询会记录 `get_tool_schema` Root Span（`kind=schema`），供历史记录与 CLI 追踪兼容。

进入执行器的调用至多产生一个 `upstream.call`。`gateway.dispatched` 表示工具请求已交给传输或已启动执行进程。`gateway.phase` 用于区分本地准备、MCP 握手和执行。握手、只读补试和退避都计入同一个耗时，OTLP 的 `upstream.retry` 事件与本地 `detail.upstream` 仅记录尝试次数、受控原因等诊断信息。网关默认最多尝试两次。嵌入宿主可设置 `core.Options.UpstreamRetry`，环境变量 `GATEWAY_UPSTREAM_MAX_ATTEMPTS` 在该选项为零时生效。设为 1 可关闭补试，最大值为 10。使用前置代理时应关闭代理对整个 `invoke_tool` 请求的自动重放。

收到 `upstream_outcome_unknown` 表示写可能已经生效，应先查询上游记录。握手补试和工具执行共用一次审批，返回该错误时已成功核销的审批单不能再次使用。stdio 会话默认包含进程状态，进程中断后，只有宿主明确声明能跨进程读取的工具可以自动恢复执行。

自托管采集配置与并发查询见[工具调用遥测](../../examples/call-telemetry/README.md)。

外部宿主的 OTel 采样率仅控制遥测导出。本地审计独立记录网关 span，传给下游的 trace context 继续使用宿主的采样标志。
