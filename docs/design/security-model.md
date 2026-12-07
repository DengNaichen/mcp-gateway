# 安全模型与信任边界

本文档定义 MCP Gateway 的安全边界、密码学验证机制、策略与审批不变量、受控 CLI 隔离以及凭据脱敏规则。具体配置步骤见 [仓库作用域、策略与凭据护栏](../guides/scopes-and-guardrails.md)，并发锁与数据库结构见 [系统架构总览](architecture.md)，HTTP 线缆语义见 [HTTP API 契约](../api/README.md)。

## 1. 威胁模型与本机回环边界

默认装配面向单机本地开发场景。桌面端、`mgw` CLI/TUI 与 Coding Agent 运行在同一本机操作系统用户下，因此网关的安全目标不是隔离恶意本机 root 或同用户进程，而是提供**本机护栏（Local Guardrail）**：防范 Agent 误操作、提示注入以及经由网关路径发生的越权或凭据泄露。

- **强制回环绑定**。[`gateway.NewWithOptions`](../../internal/gateway/store.go) 在启动时解析监听地址，经 [`access.LoopbackHost`](../../internal/access/access.go) 校验主机必须是 `localhost` 或回环 IP（`127.0.0.1`、`::1`），否则拒绝启动。
- **Host 头校验**。HTTP 层中间件 [`protectAccess`](../../internal/api/access.go) 对每个请求剥离端口后再次校验 `Host` 是否为回环地址，拒绝 DNS Rebinding 等非回环 `Host` 请求（返回 `403`）。
- **同用户进程边界说明**。共享同一操作系统用户的其他进程在 OS 层面仍有权读取该用户文件或调用已登录的外部 CLI。要让某服务的调用完全受网关约束，需配合登出本机持有明文令牌的外部 CLI（例如 `gh auth logout`），仅把令牌交给网关凭据库托管。macOS 上网关托管的凭据存于 ACL 只信任网关程序代码签名的钥匙串条目（见第 5 节），其他进程读取会触发系统授权弹窗；Linux / 无界面部署的环境变量凭据没有这层隔离。

管理接口 `/api/*` 对本机用户与同用户 Agent 开放，不区分调用方身份。作用域、策略与审批约束经 `discover_tools`、`invoke_tool` 及相应执行入口发起的调用。配置变更通过审计日志追溯。桌面端选择「仅配置变更」，或运行 `mgw events list --kind config`，可查看对象类型、ID、操作和变更字段名。请求头、环境变量与凭据只记录容器名或键名。SQLite 在同一事务内提交配置与审计事件，提交后事件才进入桌面端的近期活动缓存。凭据库先保存密钥，审计事务失败时由凭据库恢复原快照。OAuth 登录地址在开始事件写入后返回，授权凭据在令牌保存时留痕。

## 2. `scope.key` 签名与防重放模型

仓库隔离由本机 [`cmd/gateway-hook`](../../cmd/gateway-hook)、[`internal/workspace`](../../internal/workspace) 与 [`internal/scope`](../../internal/scope) 协同实现：

- **密钥与凭证格式**。网关启动时在数据目录下生成 `<data>/scope.key`（32 字节随机数，Unix 上为 `0600`，Windows 使用当前用户专属 ACL），仅由网关进程与本机 Hook / `mgw` 共享。凭证格式为 `v1.<claims>.<hmac_sha256>`，有效期 `60s`，携带 128-bit 随机 `jti`。
- **请求完整性绑定**。签发方采集会话 `cwd`、渠道身份（`channel`）、操作名（`op`）、可选宿主追踪 ID（`sid`、`turn`、`call_id`，每项上限 256 字节）以及剥离保留字段 `_gw_ctx*` 后的规范化参数哈希（`args_hash`）。MCP 入口经 `_gw_ctx`（Dev 渠道为 `_gw_ctx_mcp_gateway_dev`）传递并由服务端剥离；REST 入口经 `X-Gateway-Scope` 请求头传递。
- **Antigravity MCP 参数**。Hook 对直接调用及 lazy 调用内层 `Arguments` 使用同一规则。标为 `agent=antigravity` 的 MCP 入口在计算哈希和严格解码前同样移除顶层 `toolSummary`。该字段供宿主界面使用。所有实参及其嵌套字段仍受签名绑定，可选字段的缺失和显式 `null` 分别参与哈希。JSON 数字按精确十进制值绑定，等值小数或指数写法产生同一个哈希。
- **JTI 防重放与满载 fail-closed**。[`jtiCache`](../../internal/scope/verify.go) 跟踪有效窗口内的已消费 `jti`，上限为 `65536` 条。达到阈值或每 256 次消费时先清理已过期条目；若未过期条目仍达上限，缓存采取 fail-closed 拒绝新凭证，绝不提前淘汰未过期的 `jti`。
- **服务端独立锚点解析**。网关不信任客户端上报的仓库 ID 或远端 URL，而是根据验签后的 `cwd` 调用 `workspace.Identify` 独立重算锚点：Git 仓库严格按本地 `common_dir` 匹配已绑定仓库，非 Git 目录按最长路径前缀匹配 `root_paths`。**未绑定的 Git 仓库绝不回退继承父级非 Git 目录的 `root_paths`**；`remote_hint` 仅作观测记录，永不作为授权依据。
- **Hook fail-open vs 服务端 fail-closed**。Hook 在内部异常或缺少 `scope.key` 时 fail-open 返回空操作，避免阻塞宿主编辑器；当服务端 `scope_state.enforce=true` 时严格执行 fail-closed：缺少凭证返回 `403 scope_required`，多根工作区歧义返回 `403 ambiguous_workspace`，渠道不匹配、超时、`args_hash` 不符或 `jti` 重放返回 `403 scope_invalid`。只读调试路由（`/api/discover`、`/api/catalog`、`/api/catalog/services`、`/api/tools/{id}/schema`）允许显式传入 `sim_scope` 模拟作用域；真实工具执行路由（`/api/invoke`、`/api/cli/exec`）一律禁止传入 `sim_scope`（返回 `403 scope_invalid`），防止本机调用方绕过签名工作区作用域。

## 3. 策略、审批与声明式 Skill 信任边界

### 3.1 策略评估与审批单绑定

[`core/policy/policy.go`](../../core/policy/policy.go) 是零 I/O 纯引擎，按 `availability -> skill -> deny -> baseline -> approve -> allow` 顺序求值并在首个终结阶段返回。[`internal/governance`](../../internal/governance) 提供策略规则与 Skill 准入数据。

嵌入宿主提供的主体标识应在租户与签发者之间唯一。静态规则与基线授权均可指定主体、角色集合（任一匹配）和属性（全部匹配）。当调用命中 `approve` 规则时，[Core](../../core/approval/binding.go) 计算 SHA-256 `request_hash`；[本地后端](../../internal/governance/approval.go) 创建或复用 `approvals` 表记录。`request_hash` 绑定以下全部维度，任何一项变更都会使审批单失效（返回 `403 approval_invalid`）：

- 宿主提供的主体标识（如有）、客户端 `agent`、仓库 ID（未绑定仓库时额外绑定已验证的文件系统锚点 `git_common_dir` 或 `root`，防止跨目录重放）
- 协议 `kind`、服务 ID、工具 ID、工具 `input_schema` 的 SHA-256、剥离 `_gw_ctx*` 后的规范化参数哈希
- 上游目标指纹（[`targetFingerprint`](../../core/approval/target.go)，与凭据清除共用同一定义）：所有服务绑定 `kind` 与原样的 `transport`；HTTP 与远程 MCP 绑定 `endpoint`；stdio MCP 绑定解析为绝对路径的 `command`、`args` 与 `work_dir`；受控 CLI 绑定 `command` 与 `command_sha256`。HTTP 工具另外绑定 `method`、`path`、`adapter` 与 `http` 映射。改指上游目标会使旧审批自动作废
- 若调用声明了 `skill_id`，一并纳入哈希

审批生命周期不变量：

- **TTL 与上限**：待审批有效期 30 分钟，批准后可执行窗口 5 分钟，单次执行租约 2 分钟（长于上游 45 秒调用超时）；同一 客户端 `agent` 最多同时存在 20 条待审批请求，超出返回 `429 rate_limited`。
- **重试前复检与租约互斥**：携带 `approval_id` 重试时，网关持有 `publicationConfigMu.RLock()`。Core 在当前快照内重新计算策略与审批哈希，其中包含受控 CLI 的二进制指纹。若策略已收紧为 `deny` 或工具已禁用，治理服务撤销已批准的审批单并返回 `403 policy_denied`。通过后原子领取单次执行租约（状态变为 `executing`），并发重放返回 `403 approval_already_used`，执行结束后标记 `consumed`。
- **脱敏存储**：审批单的 `args_redacted` 与人工审批备注 `decision_note` 在落盘前均经过响应与审计脱敏器处理。

### 3.2 声明式 Skill 的信任定位

REST（`skill_id`）、MCP（`X-Gateway-Skill`）和 `/api/cli/exec` 允许调用方声明所属 Skill。治理服务读取 `skills` 表，策略引擎核对 `enabled`、`allowed_repos` 与 `allowed_services`。`skill_id` 的信任级别是调用方自声明。

- HMAC 签名证明的是请求体完整性与本机工作区作用域，不证明进程内究竟由哪个提示词或 Skill 发起调用。
- 审计日志显式记录 `skill_trust: "declared"`，提醒审阅者区分「已验签的仓库上下文」与「自声明的 Skill 标签」。省略 `skill_id` 时按普通策略链评估。

## 4. 受控 CLI 二进制与执行隔离

受控 GitHub CLI（`kind: "cli"`）由 [`internal/cliexec`](../../internal/cliexec) 实现，用于把高权限 `GH_TOKEN` 与本机通用 Shell 隔离：

- **注册期钉扎（`cliexec.Pin`）**。配置只允许指定 `command` 和唯一的 `env: {"GH_TOKEN": "${GH_TOKEN}"}`，拒绝多余参数、请求头、端点或 OAuth 配置。网关解析可执行文件绝对路径与符号链接，校验其为可执行常规文件，计算并持久化 `command_sha256`。后续更新二进制必须在保存配置时显式提交新 SHA-256；运行前检测到路径漂移、符号链接篡改或哈希不符一律返回 `409 cli_binary_changed`。
- **每调用临时副本与文件身份校验**。在 Unix 上，每次执行在网关数据目录（须由当前网关用户拥有且权限严格为 `0700`）下创建独立临时目录 `cliexec-run-*`，用 `O_NOFOLLOW` 打开源文件并复制出 `0500` 权限的 `bin/gh` 副本，随后将 `bin` 与运行目录权限收紧为 `0500`。启动子进程前再次通过 `verifySnapshot` 验证 `os.SameFile`（设备号与 inode 一致）、文件权限 `0500` 与 SHA-256 哈希，压缩路径替换的 TOCTOU 窗口。Windows 在当前用户拥有的数据目录中创建配有用户专属 ACL 的临时目录，拒绝打开重解析点，持有禁止写入和删除共享的文件句柄，并在启动 `gh.exe` 前检查文件身份、只读属性和 SHA-256。
- **固定能力白名单与无原始透传**。`ParseGHArgs` 仅接受 8 个固定子命令（只读：`pr.list`、`pr.view`、`issue.list`、`issue.view`、`repo.view`；写入：`issue.comment`、`pr.comment`、`pr.merge`），强制校验 `OWNER/REPO` 正则与数值/长度上限，再由 `RenderGHArgs` 从类型化参数重新渲染 `argv`，从不透传原始命令行。
- **最小化进程环境与输出边界**。子进程通过 Unix 进程组或 Windows Job Object 管理后代进程。Unix 环境变量锁定为独立临时 `HOME`/`XDG_CONFIG_HOME`/`GH_CONFIG_DIR`/`TMPDIR`与 `PATH=/usr/bin:/bin`。Windows 使用独立 `USERPROFILE`、`APPDATA`、`LOCALAPPDATA`、`GH_CONFIG_DIR`、`TEMP` 与系统目录 PATH。两端均禁用提示与分页、显式设置不存在的 `GIT_DIR` 以防发现祖先仓库 Git 配置，并只注入托管的 `GH_TOKEN`。`stderr` 丢弃到空设备避免诊断信息带出凭据；`stdout` 限制 512 KiB（超限返回 `cli_output_limit`）；输出先按固定字段白名单投影，再经 `SecretVariants` 替换原文、URL 编码与多种 Base64 变体为 `[redacted]`。

## 5. 凭据托管与投影前脱敏

- **钥匙串 ACL 信任对象**。[`secrets.Keychain`](../../internal/secrets/keychain.go) 在网关进程内经 `purego` 加载 Security.framework，以 `SecItemAdd`/`SecItemUpdate`/`SecItemCopyMatching` 读写服务名 `mcp-gateway.credentials.v2` 的登录钥匙串条目。条目默认 ACL 只信任创建它的程序：桌面端中是 `MCP Gateway.app` 的代码签名，其他进程（包括 `/usr/bin/security`）读取需经系统授权弹窗。旧版经 `/usr/bin/security` 写入的 `mcp-gateway.credentials.v1` 条目信任的是该系统工具、可被同用户进程静默读取，启动时按“旧条目为准 → 写入并回读校验 `v2` → 删除旧主条目（切换点）→ 删除分片”迁移，任何失败都阻止启动，详见 [凭据存储](../guides/scopes-and-guardrails.md#从旧版条目迁移)。Dev 渠道与本地编译产物没有稳定签名，每次重编译后首次读取会弹窗。
- **Windows 凭据保护**。Windows 桌面端通过用户级 DPAPI 加密凭据集合，以渠道和规范化数据目录隔离密文。同一 Windows 用户下的进程可使用相同的 DPAPI 身份。
- **密钥库原子回滚**。[`secrets.Store.UpdateKeys`](../../internal/secrets/persistence.go) 在持有写锁时枚举并先向后端持久化凭据变更，再提交配置到 SQLite；配置提交失败时自动恢复旧凭据快照；若恢复写入本身也失败，下一次写入（即使没有变更）会重新持久化当前快照。凭据错误消息永不包含密钥值。删除服务或替换 `headers`/`env` 时自动清理不再被引用的凭据。
- **目标变更作废凭据**。服务的上游目标指纹（与审批单共用，见 3.1）变化时，[`commitServer`](../../internal/gateway/credentials.go) 在同一次 `UpdateKeys` 中清除该服务未随请求重新提供的全部 `server/<id>/` 凭据与 `oauth/<id>/` 会话，并撤销进行中的 OAuth 授权与内存令牌源。`PUT`/`PATCH /api/servers` 与重新导入 OpenAPI 都经过这一路径；管理接口不区分人与 Agent 调用方，因此这一规则阻止“改指目标后借 allow 工具外发密钥”。
- **环境变量展开限制**。[`internal/gateway/credentials.go`](../../internal/gateway/credentials.go) 中的 `serverProcessEnv` 拒绝展开任何以 `GATEWAY_` 开头的进程环境变量，防止通过配置占位符探测网关自身运行配置。受控 CLI 服务走 `lookupServerSecretOnly`，只读取网关凭据库中的 `GH_TOKEN`，不回退宿主进程环境变量。
- **脱敏严格早于字段投影**。[`core.Runtime.Invoke`](../../core/invoke.go) 在收到上游响应后，必须先执行 `remote.RedactResponse`（遮盖敏感键名、当前服务展开后的 `headers`/`env` 值、活跃 OAuth 令牌、服务自定义 `redact_fields` 路径与可选 `redact_emails`），再执行 `remote.Project` 字段裁剪。
- **审计与错误净化**。审计记录写入前经 `upstream.RedactAuditDetail` 遍历全部已配置服务密钥、模型密钥与 CLI 令牌变体；返回给调用方的错误文本经 `Gateway.ErrorDetail` 替换已知密钥为 `[redacted]` 并截断至 4000 字符；`invoke` 失败写入审计日志时仅保留稳定错误码（见 [Core 审计](../../core/audit.go)），不落盘原始下游错误报文或参数值。


- **实参摘要**。调用审计只在取得已验签会话或回合标识时记录 `args_digest`。使用进程内 HMAC-SHA256 密钥，30 分钟轮换，进程重启后重新生成。摘要绑定身份、仓库、会话或回合及工具。规范化前递归剔除凭据键、已配置的脱敏路径和网关保留上下文字段。历史摘要不参与权限校验或审批绑定。

## 桌面 WebView

桌面窗口从二进制内嵌的 Svelte 静态资源加载应用。窗口拒绝外部页面导航和新窗口请求。可信页面通过 mygo 的 `Gateway` binding 调用桌面操作。Go 宿主根据当前实例创建 `apiclient`，读写网关仍经过已有的 `/api/*` 访问控制。客户端配置、插件和桌面偏好由宿主本地处理。原型由独立的 Vite 入口注入模拟数据。

已启用规则必须显式填写仓库、服务和访问范围，全匹配使用 `*`。SDK 拒绝处理含无效启用规则的快照。

