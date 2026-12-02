# 安全模型与信任边界

MCP Gateway 面向个人本机开发场景，仅监听本机回环地址（`localhost` / `127.0.0.1` / `::1`），并拒绝非回环 `Host` 请求头。

## 本机护栏（Local Guardrail）

桌面端、`gatewayctl` CLI / TUI 与 coding agent 运行在同一本机用户下。本机护栏用于防范误操作、提示注入以及通过网关路径实施的越权调用，核心由以下机制组成：

- **回环绑定**：服务端启动时强制校验监听地址为回环地址，HTTP 层拒绝非回环 `Host`。
- **仓库隔离（Repo Scope）**：`ScopeEnforce=true` 时，REST 与 MCP 调用路由要求调用方携带由 Hook 签名的 `X-Gateway-Scope`（或本机显式模拟的 `sim_scope`），按当前仓库收敛可见服务与读写权限（`ro` / `rw`）。
- **静态策略与审批（Policy & Approvals）**：支持按仓库、服务、工具、读写级别配置 `deny` 与 `approve` 规则；命中 `approve` 的调用返回待审批状态，需在本机桌面端、`gatewayctl approval` 或 `gatewayctl tui` 中人工批准后单次执行。
- **凭据托管与响应脱敏**：上游服务的 API Key 与 OAuth 凭据由网关托管，不直接注入 agent 上下文；工具响应在字段投影前对已知凭据与敏感字段脱敏。`GATEWAY_` 前缀环境变量禁止从网关进程环境展开。

共享同一 OS 用户的进程理论上仍有权直接读取同一用户的文件、凭据或调用已登录的外部 CLI。本机护栏的作用域是网关调用路径；仍持有目标服务凭据的本地 CLI 需配合登出以将调用收敛到网关。

## 受控 CLI 的凭据信任边界

网关从服务凭据库读取 `GH_TOKEN`，仅传给受控的 `gh` 子进程。CLI 执行副本位于网关数据目录（`0700`）下，启动前校验设备号、inode 与 SHA-256，调用通道仅接收经过字段过滤和脱敏的结果。

接口细节见 [HTTP API 契约](api/README.md)，仓库签名与权限求交过程见 [架构文档](architecture.md)。
