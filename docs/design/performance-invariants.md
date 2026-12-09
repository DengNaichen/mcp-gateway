# 性能不变量与热点约束

本文档记录 MCP Gateway 在默认 500+ 工具目录与桌面端长驻场景下必须长期保持的性能不变量、代码边界与回归守卫。这里只写长期约束，不记录一次性优化日志或待办清单；新增性能约束按运行面追加到对应章节。

## 1. 数据面快照与预计算

- **读路径借用不可变快照，禁止全量深拷贝**：`Discover`、`Invoke`、`ServiceCatalog`、`ToolSchema`、单服务凭据读取及只读 API 必须通过 `catalog.Service.ReadOnly()` 借用 [core/catalog/snapshot.go](../../core/catalog/snapshot.go) 发布的只读版本，禁止在请求热路径或 `publicationConfigMu.RLock()` 内调用 `Snapshot()` 做全量反射深拷贝。仅写路径和跨出快照边界的可变返回值才使用拷贝。
- **静态派生结构随版本预建或懒缓存**：工具/服务 ID 映射、BM25F 分词文档（[core/routing/bm25.go](../../core/routing/bm25.go)）与编译后的 JSON Schema 校验器（`sync.OnceValues`）一律挂在不可变快照版本上，不在单次请求中重算或重编。
- **决策热路径避免无效分配**：仅使用授权结果、不消费决策轨迹的调用方走无 trace 路径（[core/policy/policy.go](../../core/policy/policy.go)）。
- **回归守卫**：[internal/catalog/perf_test.go](../../internal/catalog/perf_test.go)、[core/routing/bm25_test.go](../../core/routing/bm25_test.go) 与 `-race` 快照隔离测试。

## 2. 远程上游与 OAuth 会话

- **远程 Streamable-HTTP MCP 复用会话池**：远程 MCP 会话由 [internal/remote/mcp_pool.go](../../internal/remote/mcp_pool.go) 与 [internal/upstream/oauth_mcp.go](../../internal/upstream/oauth_mcp.go) 按服务、已验证主体及解析后的配置/凭据指纹分桶复用（带并发握手合并与空闲回收），不在单次 `invoke_tool` 重复执行完整握手与拆连。配置变更、凭据更新、令牌轮换、登出或收到 `404`/`410` 会话失效时必须立即摘除旧会话，同时保留读重试上限与写调用单次派发约束。
- **OAuth 回调按需懒启动，凭据元数据内存态维护**：存在有效缓存令牌（含内建 GitHub OAuth）时不得提前绑定本机回调端口，仅在 SDK 真正发起交互授权时按需监听（[internal/upstream/oauth.go](../../internal/upstream/oauth.go)）；令牌变更比对与脱敏密钥提取基于 [internal/upstream/oauth_session.go](../../internal/upstream/oauth_session.go) 的内存态缓存，不在每次读取或审计时重复 JSON 编解码。
- **回归守卫**：[core/mcpserver/mcp_pool_test.go](../../core/mcpserver/mcp_pool_test.go)、[internal/remote/mcp_pool_test.go](../../internal/remote/mcp_pool_test.go)、[internal/upstream/oauth_mcp_test.go](../../internal/upstream/oauth_mcp_test.go)、[internal/upstream/oauth_github_test.go](../../internal/upstream/oauth_github_test.go)。

## 3. SQLite 并发、索引与审计落盘

- **WAL 单写 + 只读池**：SQLite 保持单连接写入池（保障 `Follow()` 的单调 `rowid` 顺序与 `config_audit` 事务级临时触发器）并配独立只读连接池服务并发活动/审批读查询，连接统一启用 `synchronous=NORMAL` 与合理的 `cache_size`（[internal/store/database.go](../../internal/store/database.go)、[internal/store/store.go](../../internal/store/store.go)）。
- **高频查询必须命中索引，禁止扫描大 JSON Blob**：`activity` 的按 `kind` 过滤、最近 Agent 查询与追踪筛选（`has_trace`）以及 `approvals` 的待审批优先排序必须命中对应索引，禁止在 `activity.detail` 等大文本列上写 `instr`/`LIKE` 全表扫描。新增高频筛选条件时同步补充索引与 `EXPLAIN QUERY PLAN` 断言。
- **只读接口无变更不写盘**：审批查询与列表（[internal/store/approvals.go](../../internal/store/approvals.go)）先在同一读快照上核对覆盖过期索引，仅在确有到期记录时才切换写事务推进状态。
- **审计脱敏单次结构化完成**：结构化审计详情先脱敏再编码，并在解析后的凭据集合未变化时复用 `strings.NewReplacer`（[internal/gateway/audit.go](../../internal/gateway/audit.go)、[internal/remote/redaction.go](../../internal/remote/redaction.go)），避免多次 JSON 往返序列化。
- **回归守卫**：[internal/store/query_plan_test.go](../../internal/store/query_plan_test.go)、[internal/store/wal_test.go](../../internal/store/wal_test.go)、[internal/store/performance_test.go](../../internal/store/performance_test.go)、[internal/gateway/audit_bench_test.go](../../internal/gateway/audit_bench_test.go)。

## 4. 本机 Hook 与请求入口

- **工作区识别避免无谓 `git` 子进程**：标准仓库、linked worktree、submodule、bare 仓库与 detached HEAD 优先由纯 Go 直接解析 `.git` 元数据（[internal/workspace/identify_git_files.go](../../internal/workspace/identify_git_files.go)），仅非常规配置（条件 include、URL 重写、所有权异常等）回退 `git`；30 秒缓存过期刷新必须按规范目录做并发合并。
- **大日志文件分块倒读并预筛**：读取 Antigravity 对话日志尾部时按小块从 EOF 倒序读取并在 `json.Unmarshal` 前做字节级预筛（[internal/antigravitytrace/transcript.go](../../internal/antigravitytrace/transcript.go)），同时保持 `os.OpenRoot` 路径隔离。
- **MCP 验签与参数剥离单次解码**：规范化参数哈希与 `_gw_ctx*` 剥离复用同一次解码结果（[internal/workspace/token.go](../../internal/workspace/token.go)、[internal/api/mcp_tracking.go](../../internal/api/mcp_tracking.go)）；已确认存在的本机 Codex hook 标记使用正向内存缓存。
- **回归守卫**：[internal/workspace/identify_git_test.go](../../internal/workspace/identify_git_test.go)、[internal/workspace/token_args_test.go](../../internal/workspace/token_args_test.go)、[internal/antigravitytrace/transcript_tail_test.go](../../internal/antigravitytrace/transcript_tail_test.go)。

## 5. 控制面增量状态与条件同步

- **读路径零 SQLite 扫库**：服务就绪态（最近 1,000 条 `invoke` 滑动窗口）、最近 Agent 请求、连接检查（[internal/gateway/setup_cache.go](../../internal/gateway/setup_cache.go)）与 Skill 准入（[internal/governance/skills.go](../../internal/governance/skills.go)）均在启动时从 SQLite 加载并随写入同步增量更新，`SetupSnapshot` 与 `/api/bootstrap` 正常读路径不做全表扫描或 N+1 查询。
- **Overview 窗口**：启动时按时间索引分页读取当前 48 个 15 分钟槽内的完整请求，写入时增量更新各槽。快照中的请求数、宿主、服务与发现命中必须使用同一窗口；宿主日志按相同标识与左闭右开的时间区间查询。最近 100 条审计预览独立限长。
- **空闲轮询走 `ETag` / `304`，任何状态变化必须失效**：`GET /api/bootstrap`（[internal/api/bootstrap.go](../../internal/api/bootstrap.go)）结合实例 ID、目录/活动/审批/检查修订号、Pulse 时间槽与其余实时字段摘要生成 `ETag`；命中 `If-None-Match` 时在投影大字段之前直接返回无 body 的 `304 Not Modified`。新增会影响 `apitypes.Bootstrap` 的写入路径或定时器状态，必须同步推进对应修订号或纳入校验输入，严禁返回陈旧 `304`。
- **桌面端条件刷新静默保活**：桌面端桥接（[cmd/gateway-desktop/internal/desktop/web.go](../../cmd/gateway-desktop/internal/desktop/web.go)）与 [session.svelte.ts](../../cmd/gateway-desktop/frontend/src/data/session.svelte.ts) 串行化刷新并在 `304` 时跳过目录传输与 `boot` 引用替换，空闲周期保持零 Svelte 重渲染。
- **回归守卫**：[internal/api/bootstrap_test.go](../../internal/api/bootstrap_test.go)、[internal/gateway/readiness_test.go](../../internal/gateway/readiness_test.go)、[internal/gateway/bootstrap_bench_test.go](../../internal/gateway/bootstrap_bench_test.go)、[cmd/gateway-desktop/internal/desktop/bootstrap_test.go](../../cmd/gateway-desktop/internal/desktop/bootstrap_test.go)、[cmd/gateway-desktop/frontend/session.test.mjs](../../cmd/gateway-desktop/frontend/session.test.mjs)。

## 6. 桌面端 Svelte 5 大目录与响应式

- **按快照引用缓存索引与派生视图**：对 `servers`/`tools` 按 `Bootstrap` 引用用 `WeakMap` 建一次 `serverById`/`toolById`/`toolsByServer` 映射（[services.ts](../../cmd/gateway-desktop/frontend/src/data/services.ts)），页面级汇总与 [ReposStore](../../cmd/gateway-desktop/frontend/src/pages/repos/store.svelte.ts) 视图使用 `$derived` 缓存，禁止在普通 getter 或 `{#each}` 内部循环 `.filter` 全量工具。
- **`$effect` 仅依赖原始值键**：轮询刷新会替换顶层状态对象；涉及分页或远端查询的 `$effect`（如 [logs/Page.svelte](../../cmd/gateway-desktop/frontend/src/pages/logs/Page.svelte)）必须按归一化后的原始值键触发，禁止依赖每轮新建的对象或 `Map` 导致冲掉分页或周期重发 RPC。
- **重计算惰性化并按对象缓存**：事件原始 JSON 格式化（[logs/parse.ts](../../cmd/gateway-desktop/frontend/src/pages/logs/parse.ts)）与全文搜索归一化文本按需惰性计算并按事件对象缓存，不得在折叠态或概览卡片渲染时提前 `JSON.stringify`。
- **大列表有界渲染与高效集合操作**：工具搜索结果、大服务工具页、仓库权限抽屉与策略选择器面向 500+ 工具做首屏上限/分批展示或可搜索交互，不单帧无上限挂载全部行或原生 `<option>`；白名单查重用 `Set.has` 而非 `Array.includes`；排序复用模块级 `Intl.Collator`；后台静默刷新与手动操作分离 `busy` 状态；批量操作（如全量探测、CLI 注册）受控并发并在完成后统一刷新一次 `Bootstrap`。
- **回归守卫**：`npm --prefix cmd/gateway-desktop/frontend run check`、`python3 .agents/skills/prototype/scripts/verify-prototype.py`。

## 7. 验证与安全红线

- 修改上述任一热点路径时，优先用基线对比可复现 benchmark、查询计划或行为测试验证收益，不凭猜测加缓存。
- 任何性能优化不得削弱鉴权、脱敏、路径隔离或不可变快照不变量（例如 `TestProbeRejectsAuthGatedGateway`、全量 `-race` 测试与 `python3 scripts/check-foundation.py` 必须通过）。
