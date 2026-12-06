# 系统架构总览

本文档描述 MCP Gateway 的运行时拓扑、包分层依赖、核心运行不变量、SQLite 数据模型与双渠道隔离机制。调用时序与追踪边界见 [MCP 调用链路与追踪边界](call-flow-and-tracing.md)，工具路由策略见 [工具路由策略](routing.md)，安全与信任边界见 [安全模型与信任边界](security-model.md)，控制面契约见 [HTTP API 契约](../api/README.md)。

## 1. 系统定位与三面拓扑

MCP Gateway 是面向本地 Coding Agent 的工具发现与执行网关。它向 Agent 固定暴露两个 MCP 元工具：`discover_tools` 和 `invoke_tool`。网关默认在进程内用 BM25F 从已授权工具目录中筛选小集合工具并直接返回完整 `input_schema`，避免把全量上游 Schema 注入主模型上下文。

### Go SDK 与本地装配

[Core](../../core) 是可嵌入 Go 的无状态数据面。导入路径为 `github.com/DengNaichen/mcp-gateway/core`，使用根模块的发布标签或提交固定版本，最低要求 Go 1.27.4。宿主通过 [core.Options](../../core/runtime.go) 提供已验证身份、只读快照、按身份解析的服务凭据、审批后端、审计接收函数与追踪记录器。快照包含目录、仓库或角色授权、策略规则、本次声明的 Skill 准入及路由配置。Core 按请求读取快照，在本次配置视图内判定授权、核对审批绑定并领取租约；随后退出快照回调，调用上游并在投影前脱敏。宿主须让快照及其映射和切片在请求结束前保持不可变。审计函数同步执行，宿主在请求全部结束后关闭追踪记录器。SQL、审批状态、凭据存储、文件锁和监听地址归宿主管理。

| 入口 | 装配与状态 |
| --- | --- |
| [cmd/gateway](../../cmd/gateway)、桌面端内嵌后端 | [internal/gateway/runtime.go](../../internal/gateway/runtime.go) 将 SQLite、治理服务、Hook 作用域、模型配置、受控进程及浏览器 OAuth 接入同一个 Runtime。[internal/api](../../internal/api) 提供控制面、本机访问校验与 Hook 中间件。 |
| [cmd/gateway-core](../../cmd/gateway-core) | 从标准输入读取静态 JSON，按 `GATEWAY_CORE_TOKEN` 验证单个主体，在 `-listen` 地址提供 `/mcp`。支持远程 HTTP、远程 MCP 和服务专属的凭据环境变量映射。需要审批的调用返回 `approval_unavailable`。 |
| 外部 Go 宿主 | 在认证中间件后挂载 [mcpserver.Handler](../../core/mcpserver/mcp.go)。已有 MCP 服务用 `RegisterTools` 在自建服务器上注册网关工具，用 `HTTPHandler` 保留 W3C 追踪并设置 HTTP 传输选项。IAM 注入主体、角色及属性，宿主可提供用户 OAuth、事务型审批存储及自定义审计。两个独立 Runtime 共享同一审批后端的示例见 [跨实例集成测试](../../core/mcpserver/runtime_test.go)。 |

以下静态快照允许 `support` 角色读取指定 HTTP 服务。启动命令见[源码运行说明](../../README.zh-CN.md)。请求头模板中的 `TOKEN` 仅从该服务映射的 `ISSUES_TOKEN` 环境变量解析。通过反向代理接入时由宿主终止 TLS。

```json
{
  "principal": {"subject": "support-reader", "roles": ["support"]},
  "grants": [{"server_id": "issues", "access": "ro", "claims": {"roles": ["support"]}}],
  "catalog": {
    "servers": [{"id": "issues", "kind": "http", "endpoint": "https://issues.example", "enabled": true, "headers": {"Authorization": "Bearer ${TOKEN}"}}],
    "tools": [{"id": "issues.list", "server_id": "issues", "name": "list", "description": "List issues", "read_only": true, "enabled": true, "method": "GET", "path": "/issues", "input_schema": {"type": "object"}}]
  },
  "credential_env": {"issues": {"TOKEN": "ISSUES_TOKEN"}}
}
```

默认本地装配按职责划分为三个运行面：

1. **控制面（Control Plane）**。围绕 `/api/*` REST 接口、[`internal/apitypes`](../../internal/apitypes) 线缆契约与 OpenAPI 3.1 文档 [`docs/api/openapi.json`](../api/openapi.json) 构建。MyGo 原生桌面端（[`cmd/gateway-desktop`](../../cmd/gateway-desktop)，9 个顶层页面：`Overview`、`Services`［含市场、受控 CLI 与 Skill 准入］、`Catalog`、`Repos`［含仓库作用域与策略规则］、`Clients`、`Settings`、`Traces`、`Logs`［含审批队列］、`Playground`）、命令行工具与 7 视图终端控制台（[`cmd/mgw`](../../cmd/mgw) 及 [`cmd/mgw/tui`](../../cmd/mgw/tui)）以及路由评测（[`cmd/routingeval`](../../cmd/routingeval)）全部通过类型化 HTTP 客户端 [`internal/apiclient`](../../internal/apiclient) 访问后端。桌面端内嵌宿主仅在 `server.go` 中经 `api.Open` 和 `api.Instance` 托管 listener，禁止绕过 HTTP 契约直接调用领域层。`mgw` 与其 TUI 为独立进程客户端，不链接任何后端包。
2. **数据面（Data Plane）**。本地 Coding Agent（Codex CLI、Claude Code、Cursor、OpenCode v2、Pi、Antigravity）或 `mgw` 发起调用时，本机 [`cmd/gateway-hook`](../../cmd/gateway-hook) 采集工作区与 Git 锚点并对规范化参数求哈希，签发 `v1` HMAC-SHA256 上下文凭证注入 `_gw_ctx`（Dev 渠道为 `_gw_ctx_mcp_gateway_dev`）或 `X-Gateway-Scope`。网关在 `/mcp`（Streamable HTTP）或 `/api/discover`、`/api/invoke`、`/api/cli/exec` 入口完成验签与防重放后，依次评估身份可见性、Skill 准入、静态 `deny`、仓库作用域基线与静态 `approve` 审批规则；发现阶段用 BM25F 选择最多 `max_tools` 个工具（设置 `GATEWAY_ROUTING=hierarchical,bm25,refine` 可启用 Decisions 模型路由）；执行阶段校验入参 Schema 或固定命令白名单，分发至上游（stdio / Streamable HTTP MCP、OpenAPI 映射 HTTP、沙箱 `.mjs` 适配器或受控 `gh` CLI），并在字段投影之前完成响应脱敏。
3. **维护面（Maintenance Plane）**。由仓库 Webhook（GitHub / GitLab / Generic 验签持久化队列）或 15 秒周期调度驱动，从本地文件、直连 URL（禁用重定向）或网关自有 bare Git 缓存拉取规格。网关按来源格式选择 OpenAPI 3.0/3.1 确定性导入、原生 MCP `tools/list` 同步，或由宿主 Pi RPC 驱动无网 Docker 编码沙箱（128 MiB tmpfs）生成适配器与 `verify.mjs`。随后运行独立负责人契约与路由验收（用例存储在独立表中，对 Pi 不可见），指纹校验通过后经单一事务原子发布至工具注册表或执行版本回退。

```mermaid
flowchart LR
    subgraph CP["Control Plane (/api/* + OpenAPI 3.1)"]
        Desktop["cmd/gateway-desktop (9 顶层页面)"]
        CLI["cmd/mgw (CLI + 7 视图 TUI) / routingeval"]
        APIClient["internal/apiclient (apitypes)"]
        Desktop --> APIClient
        CLI --> APIClient
    end

    subgraph DP["Data Plane (/mcp + /api/discover,/invoke,/cli/exec)"]
        Agent["Coding Agent (6 Hosts) / mgw"]
        Hook["gateway-hook (HMAC-SHA256 _gw_ctx)"]
        AuthChain["Scope 验签/防重放 + Access + Skill + Policy/Approvals"]
        Router["routing (BM25F / optional Decisions)"]
        Upstream["upstream (MCP / HTTP / OAuth) + cliexec (gh)"]
        Agent -->|"PreToolUse / Sign"| Hook
        Hook -->|"Streamable HTTP /mcp or REST"| AuthChain
        AuthChain --> Router
        Router --> Upstream
    end

    subgraph MP["Maintenance Plane (Webhook / 15s Scheduler)"]
        Source["Git bare cache / File / URL"]
        Builder["OpenAPI | MCP sync | Pi RPC + Docker Sandbox"]
        Accept["独立契约与路由验收 (指纹绑定)"]
        Publish["原子发布 / 回退 (SQLite Tx + Snapshot)"]
        Source --> Builder --> Accept --> Publish
    end

    API["internal/api (HTTP / MCP / Webhook)"]
    GW["internal/gateway (Facade & publicationConfigMu)"]
    Governance["internal/governance (规则、Skill 准入、审批)"]
    Domains["activity / maintenance / scope / market / model 查询"]
    Reg["catalog.Service (atomic.Pointer Snapshot)"]
    DB[("SQLite WAL (17 tables)")]

    APIClient -->|"/api/*"| API
    API -->|"跨域编排与共享配置"| GW
    API -->|"领域服务入口"| Domains
    API -->|"注册表查询"| Reg
    Core["core.Runtime + core/mcpserver"]
    GW --> Core
    Core --> AuthChain
    AuthChain --> Governance
    Governance <-->|"internal/store"| DB
    GW --> Reg
    Publish -->|"UpdateWithCommit"| Reg
    Publish --> DB
    Reg <-->|"Load / Save"| DB
```

## 2. 包分层与依赖边界

`core/*` 与 `internal/*` 包严格遵循自底向上的有向无环依赖（DAG）。上层组合根与传输层向下编排领域服务，禁止任何同层循环或反向依赖。

| 层级 | 包 | 职责与硬性约束 |
| --- | --- | --- |
| **Layer 0**（基础叶节点与线缆契约） | [`buildinfo`](../../internal/buildinfo), [`registry`](../../core/registry), [`apitypes`](../../internal/apitypes), [`fault`](../../core/fault), [`secrets`](../../internal/secrets), [`retry`](../../internal/retry), [`procutil`](../../internal/procutil), [`input`](../../internal/input), [`jsonutil`](../../internal/jsonutil), [`mcputil`](../../internal/mcputil), [`policy`](../../core/policy), [`tooltrace`](../../core/tooltrace), [`tracetask`](../../internal/tracetask), [`i18n`](../../internal/i18n), [`uitext`](../../internal/uitext), [`sailpalette`](../../internal/sailpalette), [`clientplugin/github`](../../internal/clientplugin/github) | 零内部依赖，不导入任何其他 `internal/*`。其中 `policy`、`uitext`、`sailpalette` 与 `tracetask` 仅允许依赖 Go 标准库，`policy` 禁止 `database/sql`、`net/http`、`os`、`log/slog`、`sync`、`sync/atomic`。`registry` 定义服务与工具目录，本地包 [`internal/catalog`](../../internal/catalog) 的 `Service` 维护不可变快照并串行化写入，持久化成功后才发布新快照。常规目录更新中，受控 CLI 工具仅可调整启用状态。保存 CLI 服务时，`catalog.Service` 校验并替换整组受控工具，保留同 ID 工具的启用状态。`tooltrace` 收集 OTel/本地 Span；`tracetask` 按发现意图与执行服务将单个回合内的网关请求切分为任务，供桌面端与 TUI 共用；`clientplugin/github` 负责插件发布的 GitHub 传输；`uitext` 为桌面端与 TUI 共享的工具描述清洗函数；`sailpalette` 为桌面端、TUI 与 OAuth 回调页共享的 Sail 颜色与阴影取值。 |
| **Layer 1**（持久化、密码学与纯引擎） | [`store`](../../internal/store), [`routing`](../../core/routing), [`openapi`](../../internal/openapi), [`workspace`](../../internal/workspace), [`apiclient`](../../internal/apiclient), [`demo`](../../internal/demo), [`contractmock`](../../internal/contractmock), [`pluginapitest`](../../internal/pluginapitest) | `store`（依赖 `registry`）是 SQLite DDL、迁移与 SQL 语句的唯一拥有者；`routing`（依赖 `registry`）为零 I/O 纯路由引擎，禁止 `database/sql`、`net/http`、`os`、`log/slog`、`sync`、`sync/atomic`；`openapi`（依赖 `registry`）负责 OpenAPI 3.0/3.1 解析与 HTTP 绑定；`workspace`（依赖 `buildinfo`）负责工作区锚点与 HMAC scope token；`apiclient`（仅依赖 `apitypes`）封装 `/api` 类型化客户端，仅限 `cmd/*` 导入。`demo`（依赖 `registry`）提供演示目录和响应数据。`contractmock`（依赖 `input`、`mcputil`）为维护验收启动回环 MCP 和 HTTP mock，也为 OAuth 测试提供模拟端点。`pluginapitest`（依赖 `buildinfo`）是仅供测试导入的插件契约快照工具，见 [plugins/contract](../../plugins/contract/README.md)。 |
| **Layer 2**（后端领域服务与追踪归组） | [`access`](../../internal/access), [`activity`](../../internal/activity), [`model`](../../internal/model), [`upstream`](../../internal/upstream), [`cliexec`](../../internal/cliexec), [`scope`](../../internal/scope), [`governance`](../../internal/governance), [`market`](../../internal/market), [`maintenance`](../../internal/maintenance), [`maintenance/sandbox`](../../internal/maintenance/sandbox), [`antigravitytrace`](../../internal/antigravitytrace) | 本层包不导入 `gateway` 或 `api`。`access` 提供回环主机判定；`activity` 维护事件记录、近 12 小时运行脉冲与审计查询；`model` 统一实现 OpenAI/Gemini `/decisions`、SystemOne 分片与 `ModelProfile`；`upstream` 负责 stdio/Streamable HTTP MCP、浏览器 OAuth PKCE/DCR、OpenAPI 映射 HTTP 与脱敏；`cliexec` 负责受控 `gh` CLI 固定能力白名单、SHA-256 钉扎、临时目录隔离与输出脱敏；`scope` 实现仓库作用域评估与 JTI 防重放；`governance` 持有策略规则缓存，经 `store` 管理规则、Skill 准入及其配置审计，并管理审批生命周期与执行租约；`market`（依赖 `fault`、`i18n`、`input`、`registry`）负责内置目录与远程市场；`maintenance` 负责维护与验收，并调用同层的 `maintenance/sandbox`；`maintenance/sandbox` 封装 Docker/本机 Node 沙箱与 Pi RPC，禁止依赖 `upstream`、`store` 或其父包 `maintenance`；`antigravitytrace`（直接依赖 `tooltrace`、`workspace`）读取本地 Antigravity 会话记录，定位 Hook 调用所属的用户回合并匹配历史追踪的回合归组。 |
| **Layer 3**（组合根与传输层） | [`gateway`](../../internal/gateway), [`api`](../../internal/api) | `gateway` 作为应用外观与跨域协调根，注入领域接口适配器，持有跨域锁 `publicationConfigMu`，禁止导入 `net/http`。`core/mcpserver` 负责两个元工具的传输与展示；`api` 负责本机 HTTP/Webhook 传输与 Hook 校验，承载 `apiRoutes` 路由表、OpenAPI 3.1 生成器、wire 转换、错误到 HTTP 状态码映射以及本机 MCP 错误映射。 |
| **Layer 4**（宿主入口与本机客户端工具） | [`cmd/gateway`](../../cmd/gateway), [`cmd/gateway-desktop`](../../cmd/gateway-desktop), [`cmd/mgw`](../../cmd/mgw), [`cmd/gateway-hook`](../../cmd/gateway-hook), [`cmd/gateway-plugin-release`](../../cmd/gateway-plugin-release), [`cmd/routingeval`](../../cmd/routingeval), [`cmd/sshlogs`](../../cmd/sshlogs), [`clientconfig`](../../internal/clientconfig), [`clientplugin`](../../internal/clientplugin), [`plugins/`](../../plugins) | `cmd/gateway-desktop`（除 `server.go` 通过 `api.Open` / `api.Instance` 托管后端外）、`cmd/mgw`（含 `tui`）和 `cmd/routingeval` 均通过 `apiclient` 与 `apitypes` 经 HTTP 访问后端。`cmd/gateway-plugin-release` 在发布流水线中生成签名插件清单。`clientconfig`、`clientplugin` 与内嵌 `plugins/` 仅操作本机客户端配置与 6 个官方插件，禁止后端包或 `/api` 导入。 |

### API 调用领域服务

[`api.server`](../../internal/api/server.go) 持有 `gw *gateway.Gateway`，并从 [`gateway.Services`](../../internal/gateway/services.go) 接收 `activity`、`maintenance`、`scope`、`market`、`registry` 和 `model`。调用入口由操作的协调职责决定。

- 领域服务拥有操作入口时，API 直接调用注入的服务，包含它负责的读写。比如 `scope` 解析请求作用域，并负责仓库绑定、覆盖规则与作用域开关的修改。API 也直接读取活动记录和管理端注册表快照，通过 `ModelQueries` 读取模型配置和档案。
- 调用需要网关跨域编排或维护共享配置不变量时，API 走 `gateway.Gateway`。执行入口直接调用 `Gateway.Runtime`；能力目录复用快照的授权判断，服务配置和 OpenAPI 导入需要协调目录及凭据，模型配置与档案、静态策略规则和 Skill 准入的写入由网关持有 `publicationConfigMu`，与维护发布同步。
- 领域工作流可以通过注入的适配器请求网关协调。比如 API 直接调用 `maintenance.Publish` 或 `Rollback`，由 [`maintenanceCatalog.UpdateCatalog`](../../internal/gateway/maintenance_adapter.go) 在 `publicationConfigMu` 下完成目录更新与发布时的指纹校验。市场安装同样从 `market` 进入，通过注入的回调保存服务和凭据、同步 MCP 工具。

```mermaid
flowchart TD
    L4_Host["Layer 4: cmd/gateway, cmd/gateway-desktop, cmd/mgw (+tui), cmd/routingeval, cmd/sshlogs"]
    L4_Local["Layer 4 (Local/Release): cmd/gateway-hook, cmd/gateway-plugin-release, clientconfig, clientplugin, plugins/"]
    L3_API["Layer 3: internal/api (Gateway + 注入的领域服务)"]
    L3_GW["Layer 3: internal/gateway (Facade, publicationConfigMu, Adapters)"]
    L2["Layer 2: access, activity, model, upstream, cliexec, scope, governance, market, maintenance (+ sandbox), antigravitytrace"]
    L1["Layer 1: store, routing (pure), openapi, workspace, apiclient, demo, contractmock, pluginapitest"]
    L0["Layer 0: buildinfo, registry, apitypes, fault, secrets, retry, procutil, input, jsonutil, mcputil, policy (pure), tooltrace, tracetask, i18n, uitext, sailpalette, clientplugin/github"]

    L4_Host -->|"HTTP (apiclient / apitypes)"| L3_API
    L4_Host -->|"Host via api.Open"| L3_API
    L4_Local -->|"Hook trace grouping"| L2
    L4_Local -->|"Direct local FS/HMAC/Release"| L1
    L4_Local --> L0
    L3_API -->|"跨域编排与共享配置"| L3_GW
    L3_API -->|"activity, maintenance, scope, market, model 查询"| L2
    L3_API --> L1
    L3_API -->|"含 registry 查询"| L0
    L3_GW --> L2
    L3_GW --> L1
    L3_GW --> L0
    L2 --> L1
    L2 --> L0
    L1 --> L0
```

### 自动化架构护栏

| 护栏工具 / 测试 | 强制检查内容 |
| --- | --- |
| [`scripts/check-foundation.py`](../../scripts/check-foundation.py) | 基于 `go list -json` 校验所有受控包的传递依赖白名单；检查 Core 及无数据库命令的生产依赖闭包，禁止 SQLite、database/sql、文件锁与本机领域包；强制 `routing` 与 `policy` 零 I/O 纯度及 `policy`/`uitext`/`sailpalette`/`tracetask` 仅依赖标准库；确保 SQL 仅存在于 `internal/store`；禁止领域层映射 HTTP 状态码；确保 Decisions/Choice 协议只在 `internal/model` 实现；校验 `maintenance/sandbox` 无 `Gateway` 或 `upstream` 耦合；校验 `procutil` 原语唯一实现；检查 `cmd -> api -> gateway` 反向边、`gateway-desktop` HTTP 边界与 `mgw` 传递隔离（`mgw-http-contract`），并调用下方两个 Go AST 边界检查脚本。 |
| [`scripts/check-api-boundaries.go`](../../scripts/check-api-boundaries.go) | 通过 Go AST 检查 `internal/` 下的非测试 Go 源文件，禁止 `internal/gateway` 导入 `net/http`，禁止 `internal/api` 与 `internal/contractmock` 之外出现 HTTP handler 原语（`upstream/oauth.go` 本机临时回调例外），确保 `httptest` 仅用于 `contractmock`。 |
| [`scripts/check-mcp-boundaries.go`](../../scripts/check-mcp-boundaries.go) | 使用 `go/types` 检查 `core/mcpserver` 与 `internal/api` 的 MCP 文件：禁止 `/mcp` 直接传递或嵌入 `apitypes`/`core`/`approval`/`gateway`/`registry` 类型、禁止调用控制面展示函数、强制使用严格解码包装器 `decodeMCPArgs` 而非原始 `json.Unmarshal`/`NewDecoder`、禁止泛型 `mcp.AddTool`、保护保留 Hook 字段 `_gw_ctx*`、要求 Schema 属性带有非空描述，并确保所有 MCP 工具仅在 `mcp.go` / `mcp_*.go` 中注册。 |
| [`.golangci.yml`](../../.golangci.yml) (`depguard` / `gosec`) | 在 lint 阶段静态拦截直接导入违规（各叶节点零内部依赖、`policy`/`routing` 纯度、`governance`、`cliexec` 与 `sandbox` 的领域依赖边界、`clientconfig`/`clientplugin` 本机隔离、`mgw` 严格 HTTP 契约白名单、`gateway-desktop` 除 `server.go` 外仅允许指定本地与契约包）。 |
| [`internal/api/contract_test.go`](../../internal/api/contract_test.go) | 守护单一真相源 `apiRoutes`：校验 `TestOpenAPIDocumentIsCurrent`（[`docs/api/openapi.json`](../api/openapi.json) 同步）、`TestRouteTableMatchesMux`（路由表与 mux 一致）、`TestHandlersUseDocumentedTypes`（AST 检查解码与响应类型）和 `TestResponsesMatchSchema`（实测响应符合 OpenAPI Schema）。 |
| [`internal/api/wire_test.go`](../../internal/api/wire_test.go) | 反射对比各领域结构体与 [`internal/apitypes`](../../internal/apitypes) 线缆孪生类型的 JSON 编码形态，防止契约静默漂移。 |
| [`internal/apiclient/client_test.go`](../../internal/apiclient/client_test.go) | `TestClientCoversEveryDocumentedRoute` 读取 `openapi.json`，校验每条已登记路由在 `apiclient` 中都有对应方法（显式豁免表除外）且客户端不请求未登记路径。 |

## 3. 核心运行机制与关键不变量

### 3.1 执行授权链与工作区作用域

网关在 `discover_tools`、`invoke_tool`、`/api/cli/exec`、`/api/tools/{id}/schema` 与 `/api/catalog` 等入口使用 `core.Snapshot.Authorize` 组装策略输入。本地装配从 [`internal/governance`](../../internal/governance) 读取 Skill 准入与当前规则。快照将工具、主体和授权条件交给纯引擎 [`core/policy`](../../core/policy) 执行有序策略链。引擎在第一个终结阶段立即停止，顺序如下：

1. **可用性（`availability`）**。校验服务与工具均处于 `enabled=true`。
2. **声明式 Skill 准入（`skill`）**。若请求携带 `skill_id`，从 `skills` 表读取准入记录，校验 `enabled=true` 且当前 `repo_id` 和 `service_id` 分别命中 `allowed_repos` 与 `allowed_services`（列表可为单个 `"*"`）。未准入直接拒绝。
3. **静态拒绝规则（`deny`）**。按稳定顺序匹配 `policy_rules` 中已启用的 `deny` 规则（按 `repo_key`、`service_id`、可选 `tool_ids` 与 `access` `*|ro|rw` 匹配），首条命中即拒绝。
4. **仓库作用域基线（`baseline`）**。当 `scope_state.enforce=true`（或模拟作用域模式）时，应用 [`internal/scope`](../../internal/scope) 解析出的单条覆盖规则：已绑定仓库按 `R > *` 解析，未绑定工作区匹配全局默认 `*`；核对工具是否在授权的 `server_id`、`ro`/`rw`（`ro` 仅放行 `read_only: true`）及可选 `tool_ids` 白名单内。
5. **静态审批规则（`approve`）**。匹配 `policy_rules` 中已启用的 `approve` 规则。发现阶段在返回项中标记 `needs_approval: true`；执行阶段首次调用返回审批挑战（`approval_required`），待人工批准后携带 `approval_id` 与完全一致的参数重试，由 `governance` 领取一次性执行租约后放行。
6. **允许执行（`allow`）**。前述阶段全部通过后放行。

关于回环校验、`scope.key` HMAC 验签、JTI 防重放、审批哈希绑定与声明式 Skill 信任边界，见 [安全模型与信任边界](security-model.md)。

### 3.2 并发模型与锁层级

1. **目录读路径（[`internal/catalog`](../../internal/catalog)）**。`catalog.Service` 通过 `atomic.Pointer[Registry]` 持有深度克隆的不可变注册表快照。`Snapshot()` 在 `Discover`、`Invoke`、`Catalog`、`ToolSchema` 等高频读路径上无锁执行，调用方无法修改已发布快照。
2. **写路径先持久化后发布**。`catalog.Service` 内部互斥锁 `mu` 串行化目录修改；`Update` 和 `UpdateWithCommit` 先在 SQLite 事务提交成功后，再原子替换 `atomic.Pointer[Registry]`。
3. **配置与发布协同锁（`Gateway.publicationConfigMu`）**。`Gateway` 持有 `sync.RWMutex` 类型的 `publicationConfigMu`，串行化服务保存与删除、OpenAPI 导入、模型配置与档案修改、静态策略规则增删、Skill 准入增删、OAuth 清理以及维护面的最终路由指纹校验与目录发布（`maintenanceAdapter.UpdateCatalog`）。静态规则与 Skill 的校验在写锁前完成，持久化、配置审计与规则缓存发布在写锁内完成。审批重试（`retryApproval`）从读取审批单到复检和领取租约持有读锁。OAuth 发起/完成检查与维护路由指纹读取也持有读锁。
4. **细粒度领域锁**。`governance.Service.mu` 保护内存策略规则切片。规则写入先提交审计事务，再获取缓存写锁。装配快照时在缓存读锁内复制规则，再按需读取 Skill 准入。涉及两把锁的路径均先获取 `publicationConfigMu`。`model.mu`、`scope.mu`、`jtiCache.mu`、`maintenance.mu`、`upstream.oauthMu` 与 `secrets.Store.mu` 各自保护所属领域状态。`maintenance` 不引用也不反向加锁 `Gateway`。

### 3.3 凭据隔离与脱敏边界

- 上游 `servers.headers` 与 `servers.env` 仅存 `${ENV_VAR}` 占位符，SQLite 不落明文密钥或 OAuth 令牌。
- macOS 桌面端通过 [`internal/secrets`](../../internal/secrets) 将模型 Key、服务凭据与远程 MCP OAuth 令牌保存到系统 Keychain，Windows 桌面端使用用户级 DPAPI。两个后端均按渠道与规范化数据目录隔离；写配置前先落凭据，提交失败则回滚凭据。无界面部署默认使用内存加环境变量，可在 macOS 或 Windows 分别通过 `GATEWAY_CREDENTIAL_STORE=keychain` 或 `GATEWAY_CREDENTIAL_STORE=dpapi` 显式启用。
- 本地装配的出站解析禁止从进程环境展开 `GATEWAY_*` 环境变量，受控 CLI 服务仅从网关凭据库读取 `GH_TOKEN` 而不回退进程环境。入站响应先执行 `remote.RedactResponse` 脱敏，再执行 `fields` 裁剪投影；审计详情与错误信息均在落盘和返回前脱敏。详细安全机制见 [安全模型与信任边界](security-model.md)。

### 3.4 服务就绪判定

[`internal/gateway`](../../internal/gateway/readiness.go) 用服务和工具的注册表快照、当前凭据与 OAuth 会话、带配置指纹的连接检查，以及最近 1000 条调用事件判定服务就绪。禁用与演示服务优先归类，当前凭据和 OAuth 缺口优先于运行错误。通过且未过期的检查可以覆盖更早的调用失败。调用成功也可以覆盖此前的失败，调用方拒绝和等待审批只保留在审计中。缺少当前通过检查的服务待验证，已有通过检查的服务根据开放工具数量判定是否就绪。

桌面端与 TUI 将 [控制面 API](../api/README.md#服务就绪) 返回的状态、原因和建议动作映射为各自的文案、分组和按钮。

## 4. 存储模型与双渠道隔离

### 4.1 SQLite 数据模型（17 张表）

所有持久化均由 [`internal/store`](../../internal/store) 统一管理，当前 Schema 版本为 `PRAGMA user_version=12`。数据库位于 `<data>/gateway.db`（`0600` 权限，开启 WAL、外键约束与 `busy_timeout(5000)`，单连接写入串行化）。

| 所属领域 | 表名 | 职责说明 |
| --- | --- | --- |
| **注册表与模型配置** | `servers` | 已注册服务 ID、排序 `position` 与 JSON 定义（仅含 `${ENV_VAR}` 占位符与受控 CLI 二进制 SHA-256）。 |
| | `tools` | 工具 ID、外键 `server_id`、排序 `position` 与 JSON 定义（Schema、HTTP 绑定、适配器引用、ACL）。 |
| | `settings` | 单行（`id=1`）当前激活的模型与路由配置（不含 API Key）。 |
| | `model_profiles` | 已保存的多组 Decisions 模型档案元数据（不含 API Key）。 |
| **审计与检查** | `activity` | 固定宽度 UTC 时间、类型、状态、耗时、脱敏详情 JSON 及结构化索引列（`repo_id`、`service_id`、`protocol`、`action`、`decision`、`rule_id`、`approval_id`、`skill_id`）。 |
| | `connection_checks` | 上游服务与模型路由的最近检查结果、配置指纹（`fingerprint`）与时间。 |
| **自动维护** | `maintenance_sources` | 每个服务的维护来源格式（OpenAPI / MCP / Pi）、仓库/URL/文件、调度周期与发布策略。 |
| | `maintenance_runs` | 维护任务版本、来源 commit、验收结果摘要、发布/回退/搁置操作者与时间（发布时的逐工具决定写入任务的工具列表）、产物 SHA-256 哈希。 |
| | `maintenance_acceptance` | 独立的负责人契约测试与路由验收用例（不向 Pi 暴露）。 |
| | `maintenance_deliveries` | 已验签的 GitHub/GitLab/Generic Webhook 事件、delivery 去重键与任务分配记录。 |
| **仓库作用域** | `scope_state` | 单行（`id=1`）全局仓库隔离拦截开关（`enforce`）。 |
| | `repositories` | 已绑定仓库实体，含 `git_common_dirs`、`root_paths` 与观测 `remote_hint`。 |
| | `scope_rules` | 仓库级作用域授权矩阵规则（主键 `repo_key`）及 `ro`/`rw`、`tool_ids` 授予清单。 |
| | `scope_observations` | 来自已验签 Hook 证据的未绑定工作区观测记录（按 `last_seen` 倒序保留最近条目）。 |
| **策略、审批与 Skill 准入** | `policy_rules` | 静态 `deny` 与 `approve` 策略规则（按仓库、服务、工具与读写级别匹配）。 |
| | `approvals` | 单次执行审批单及状态机（`pending`、`approved`、`executing`、`consumed`、`denied`、`expired`）、绑定 `request_hash`、脱敏参数、审批决定与执行租约。 |
| | `skills` | 声明式 Skill 准入白名单，包含 `enabled`、`allowed_repos` 与 `allowed_services`。 |

### 4.2 编译期 Dev / Stable 双渠道隔离

渠道身份定义在 [`internal/buildinfo/profiles.json`](../../internal/buildinfo/profiles.json)，由链接器标志（`internal/buildinfo.channel`）在编译期写入二进制，不依赖运行时环境变量。桌面端、CLI 与后台网关可在同机并行安装运行且数据互不干扰。

| 隔离维度 | Dev 渠道（源码默认编译） | Stable 渠道（正式打包发布） |
| --- | --- | --- |
| 应用名 / Bundle ID | `MCP Gateway Dev` / `NaichengDeng.mcp-gateway.dev` | `MCP Gateway` / `NaichengDeng.mcp-gateway` |
| 命令行二进制名 | `mgw-dev` | `mgw` |
| 默认监听地址 | `127.0.0.1:8789` | `127.0.0.1:8788` |
| 渠道 Slug 与配置目录 | `mcp-gateway-dev` | `mcp-gateway` |
| MCP 保留上下文字段 | `_gw_ctx_mcp_gateway_dev` | `_gw_ctx` |
| 环境变量覆盖前缀 | `GATEWAY_DEV_*`（如 `GATEWAY_DEV_DATA_DIR`） | `GATEWAY_*`（如 `GATEWAY_DATA_DIR`） |
| 自动更新 | 关闭（版本号附加 `-dev.<sha>[.dirty]`） | 启用 GitHub Releases Ed25519 签名更新源 |
