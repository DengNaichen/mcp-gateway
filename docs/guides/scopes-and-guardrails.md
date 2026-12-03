# 仓库作用域、策略审批与凭据护栏

MCP Gateway 运行在个人本机开发模式，服务端只监听回环地址（`localhost`、`127.0.0.1`、`::1`），并拒绝非回环 `Host` 请求头。本机护栏在网关调用路径上收敛 Agent 的可见能力与写操作权限，包含仓库作用域隔离、静态策略与人工审批、Skill 准入、凭据托管与响应脱敏。

安全边界与签名校验原理见 [安全模型](../design/security-model.md) 和 [系统架构总览](../design/architecture.md)，所有控制面接口的请求与响应结构见 [控制面 HTTP API 契约](../api/README.md) 与 [`openapi.json`](../api/openapi.json)。

## 1. 仓库作用域隔离

仓库作用域把本机代码仓库与上游服务解耦，避免在 A 仓库会话里误调 B 仓库关联的服务或写工具。

### 绑定仓库锚点

通过桌面端「仓库绑定」、CLI 或 `PUT /api/scopes/repositories` 绑定本地目录：

```sh
gatewayctl scope repo add /path/to/my-repo
gatewayctl scope repo add /path/to/my-repo --name my-repo
gatewayctl scope show
```

网关调用 `workspace.Identify` 识别目录类型并保存稳定锚点：

- Git 仓库（含子目录、linked worktree 与 bare 仓库）通过 `git rev-parse --git-common-dir` 解析 `git_common_dirs`。同一仓库下的所有 worktree 共享同一个 `common_dir`，绑定一次即可覆盖全部 worktree。
- 非 Git 目录保存规范化后的 `root_paths`。匹配时按路径段边界取最长前缀，因此 `/repo-old` 不会匹配 `/repo`。未绑定的 Git 仓库不会回退匹配父级非 Git 目录的 `root_paths`。
- 网关拒绝绑定过于宽泛的顶层目录，例如 `/`、`$HOME`、`/tmp`、`/Users`、`/home`、`/var`、`/etc`、`/Applications` 和 `/Library`。
- `remote_hint` 仅用于界面展示，不参与授权匹配。同一个 `common_dir` 或 `root_path` 不能重复绑定到多个仓库实体。

当已验签的 Hook 上报了未绑定的本地工作区时，网关按指纹去重写入观测记录（最多保留 100 条），在桌面端「仓库绑定」和 `GET /api/scopes` 的 `observed` 列表中可见，绑定该仓库后对应观测条目自动清理。

### 规则优先级与授权粒度

作用域规则采用两层整条覆盖模型：

1. 当前工作区命中已绑定仓库 `R` 时，如果存在 `repo_key == R` 的规则，则完全使用规则 `R`。
2. 否则使用全局默认规则 `repo_key == "*"`（新安装默认为空授权列表）。

为仓库 `R` 写入显式规则后（即使 `grants` 为空列表），整条规则会覆盖 `*`，之后对 `*` 的修改不会再影响 `R`。需要恢复继承 `*` 时，删除 `R` 的规则即可：

```sh
# 授予某个仓库对 github 的只读权限，或限定到具体工具子集
gatewayctl scope grant my-repo github --access ro
gatewayctl scope grant my-repo github --access rw --tools github.get_issue,github.list_pull_requests

# 撤销该仓库下对单个服务的授权（若列表变空，会保留显式空规则）
gatewayctl scope revoke my-repo github

# 删除仓库的显式规则，恢复继承 * 默认规则
gatewayctl scope rule rm my-repo
```

删除 `*` 规则（`DELETE /api/scopes/rules?repo_key=*`）不会移除该条目，而是把它的 `grants` 清空。每条 `ServiceGrant` 包含 `server_id`、`access`（`ro` 仅允许 `read_only: true` 工具，`rw` 允许该服务读写两类工具）和可选的 `tool_ids`（为空表示该服务下符合读写级别的所有已启用工具）。

### Hook 签名与 6 类客户端

客户端插件和 Hook 脚本通过 `gateway-hook` 生成短期 HMAC-SHA256 上下文凭证（`v1`，有效期 60 秒，带随机 `jti` 防重放，详情见 [系统架构总览](../design/architecture.md)）：

| 客户端 | 接入方式 | 注入与工作区来源 |
| --- | --- | --- |
| Claude Code、Codex CLI | `gateway-hook claude` / `gateway-hook codex` | 拦截 `PreToolUse`，读取事件中的 `cwd` 与会话/轮次字段 |
| Cursor | `gateway-hook cursor` | 拦截 `preToolUse`，读取 `cwd` 与 `workspace_roots` |
| Antigravity | `gateway-hook antigravity` | 拦截 `PreToolUse` / `pre_tool_execution`（兼容 lazy MCP 包装参数），读取 `cwd` 与 `workspacePaths` |
| OpenCode v2、Pi | `gateway-hook sign --agent <opencode\|pi> --cwd <dir> --op <tool>` | 由插件在调用前传参签名并将结果写回工具参数 |

可通过 `gateway-hook snippet <agent>` 或 `gatewayctl scope snippet <agent>` 查看对应客户端的配置片段；推荐使用 `gatewayctl plugin install` 或桌面端「连接客户端」统一管理，详见 [客户端接入与 CLI](clients-and-cli.md)。

MCP 工具调用把签名凭证写入按渠道隔离的顶层保留字段：Stable 渠道使用 `_gw_ctx`，Dev 渠道使用 `_gw_ctx_mcp_gateway_dev`。Stable 与 Dev 的 Hook 可以并存于同一宿主，验签计算参数哈希时会自动剥离所有 `_gw_ctx*` 字段。

REST 调用通过 HTTP 请求头 `X-Gateway-Scope` 传递凭证。`gatewayctl` 的 `list`、`search`、`schema`、`call`、`exec` 默认使用 `-scope auto`，自动读取本地 `<data>/scope.key` 并以当前工作目录签名；显式传入 `-scope off` 可发送未签名请求。

在 Cursor 和 Antigravity 的多根工作区下，若事件包含多个根目录，只要显式 `cwd` 落入其中一个根目录内，或所有根目录都属于同一个 Git `common_dir`（例如主仓库和 linked worktree 同时打开），Hook 就能唯一确定仓库；否则会在凭证中标记 `ambiguous: true`。

### Fail-open 与 `enforce` 拦截开关

`gateway-hook` 在本地遇到 `scope.key` 尚未初始化、输入超限或解析错误时，默认 fail-open（输出无害放行并以退出码 0 结束），避免阻断宿主 Agent 运行。真正的隔离强制力由服务端 `enforce` 开关控制：

- 默认 `enforce: false`（观测模式）：携带合法凭证的请求会记录工作区观测和事件元数据，未携带凭证或未授权的请求仍按兼容模式放行。
- 开启 `enforce: true`（桌面端「仓库绑定」、`gatewayctl scope enforce on` 或 `PUT /api/scopes/mode`）：所有 MCP 工具调用和 REST 执行接口必须通过作用域校验，否则返回 `403` 与明确的错误码：
  - `scope_required`：缺少当前渠道的 `_gw_ctx*` 字段或 `X-Gateway-Scope` 请求头。
  - `ambiguous_workspace`：多根工作区包含多个不同仓库，无法唯一定位单一作用域。
  - `scope_invalid`：凭证签名错误、渠道不匹配、操作名或参数哈希不匹配、凭证过期、重放消费、`cwd` 不存在或未知 `agent`。

### 模拟视角（`sim_scope`）与策略预演

在不切换真实工作目录的前提下，可以在控制台或 API 预览任意仓库的可见工具和权限效果：

- 桌面端「路由沙盒」可直接选择任意已绑定仓库、未绑定新仓库（`*`）或完整视角进行路由发现与 Schema 预览。
- `POST /api/discover` 在 JSON 请求体中传 `"sim_scope": {"repo_key": "<仓库ID或*>"}`；`repo_key` 为空字符串时表示完整视角。工具执行路由（`/api/invoke`、`/api/cli/exec`）禁止传入 `sim_scope`，开启仓库隔离拦截时必须携带已签名的 `X-Gateway-Scope` 凭证。
- GET 读取路由（`/api/catalog`、`/api/catalog/services`、`/api/tools/{id}/schema`）通过查询参数 `sim_scope=<仓库ID或*>` 指定（`sim_scope=` 空值同样表示完整视角）。
- 命令行可用 `gatewayctl policy eval` 预演单次判定，不执行上游工具，也不写审计日志：

```sh
gatewayctl policy eval --tool github.create_issue --repo my-repo
```

## 2. 静态策略与人工审批

除仓库基线授权外，还可以为特定仓库、服务、工具或读写级别配置显式的 `deny` 和 `approve` 静态策略规则。

### 评估顺序与规则字段

网关在每次工具调用时按固定顺序评估，命中第一个终结阶段即停止：

1. 工具与服务的启用状态。
2. Skill 准入检查（仅当请求声明了 `skill_id` 时执行）。
3. 静态 `deny` 规则（按规则顺序命中第一条生效）。
4. 仓库 `scope_rules` 基线检查（仅在 `enforce: true` 或 `sim_scope` 时执行）。
5. 静态 `approve` 规则（按规则顺序命中第一条生效）。
6. 默认 `allow`。

通过桌面端「仓库绑定」下方策略区、`PUT /api/policies/rules` 或 `gatewayctl policy add` 创建规则：

```sh
# 要求所有仓库下全部写工具都经过人工审批
gatewayctl policy add --effect approve --repo '*' --service '*' --access rw --reason '写操作需要人工确认'

# 禁止在 prod-repo 中调用指定工具
gatewayctl policy add --effect deny --repo prod-repo --service github --tools github.merge_pull_request --reason '生产库禁止自动合并'

gatewayctl policy list
gatewayctl policy rm <rule_id>
```

规则字段说明：

- `effect`：`deny` 或 `approve`。
- `repo_key`：`*`（所有仓库）或已绑定仓库 ID。
- `service_id`：`*`（所有服务）或已注册服务 ID。
- `tool_ids`：可选的工具 ID 数组；为空时匹配该服务下的全部工具。
- `access`：`*`、`ro` 或 `rw`。注意这里的 `rw` 与仓库授权中的含义不同：在静态策略中，`ro` 仅匹配只读工具（`read_only: true`），`rw` 仅匹配写工具（`read_only: false`），这样配一条 `--access rw` 的 `approve` 规则不会拦截只读查询。
- `enabled` 与 `reason`：控制规则开关以及返回给审批单和审计日志的说明文本。

### 审批队列与裁决方式

工具调用命中 `approve` 规则时，网关创建或复用一条待审批记录并返回挑战响应：

- REST 接口（`/api/invoke`、`/api/cli/exec`）返回 HTTP `202` 与 `approval` 对象（含 `approval_id`、`summary`、`expires_in`）。
- MCP `invoke_tool` 返回 `status: "approval_required"` 及相同的 `approval` 字段。
- `gatewayctl call` 和 `gatewayctl exec` 在 stdout 打印带 `approval_id` 的 JSON，并以退出码 `75` 退出。

审批单生命周期限制如下：

- 待审批（`pending`）默认有效 30 分钟，过期后自动转为 `expired`。
- 批准后（`approved`）有 5 分钟重试窗口，领取执行时持有 2 分钟租约（`executing`），执行完成后记为 `consumed`。
- 同一 客户端 `agent` 最多同时存在 20 条 `pending` 审批单，超出时返回 `429 rate_limited`。

可通过三种界面裁决待审批请求：

- 桌面端：打开「审计日志」，待审批请求固定置顶显示（侧栏徽标数字即待审批数量），点击批准或拒绝并可填写备注。
- CLI：使用 `gatewayctl approval` 子命令：

```sh
gatewayctl approval list --status pending
gatewayctl approval show <approval_id>
gatewayctl approval approve <approval_id> --note '已核对目标分支'
gatewayctl approval deny <approval_id> --note '参数有误'
```

- 终端控制面：运行 `gatewayctl tui`，切换到审计视图，选中待审批条目后按 `a` 批准或按 `d` 拒绝。

### 单次重试与严格绑定

审批通过后，调用方必须携带 `approval_id` 以完全相同的参数重新发起请求：

```sh
gatewayctl -args '{"owner":"acme","repo":"app","title":"fix"}' call -approval <approval_id> github.create_issue
gatewayctl exec -skill release -approval <approval_id> -- pr merge 42 -R acme/app --squash
```

MCP 调用在 `invoke_tool` 参数中传入 `approval_id`；REST 调用在请求体传入 `approval_id`。重试受以下约束保护：

- 审批单哈希绑定了 Agent、仓库 ID（未绑定仓库则绑定 `git_common_dir` 或目录根路径）、服务协议与目标定义（HTTP 端点/映射、MCP 端点/stdio 命令、受控 CLI 的 `command_sha256`）、工具 ID 与输入 Schema、规范化参数以及 `skill_id`。任何一项变化都会返回 `403 approval_invalid`。
- 重试前会重新计算当前最新策略和工具启用状态。如果等待审批期间管理员新增了 `deny` 规则或禁用了工具，网关会吊销审批单并返回 `403 policy_denied`。
- 每个审批单只允许成功领取执行一次，并发或二次复用会返回 `403 approval_already_used`。

## 3. Skill 准入控制

当 Agent 通过特定 Skill（例如发布流程或故障排查脚本）发起调用时，可以为该 Skill 声明独立的仓库与服务白名单。

### 配置 Skill 白名单

通过 `GET /api/skills`、`PUT /api/skills`、`DELETE /api/skills/{id}` 或 CLI 管理：

```sh
# 仅允许 release skill 在 my-repo 中访问 gh 和 sentry 服务
gatewayctl skill save --id release --name '发布流程' --repos my-repo --services gh,sentry

# 允许在所有仓库访问所有服务（通配符 * 只能单独使用，不能与其他 ID 混写）
gatewayctl skill save --id readonly-triage --repos '*' --services '*'

gatewayctl skill list
gatewayctl skill rm release
```

`allowed_repos` 填写网关仓库 ID，`allowed_services` 填写上游服务 ID。如果 `enabled` 为 `false`，该 Skill 声明的调用一律拒绝。

### 传递 `skill_id` 与审计查询

- MCP：在 `invoke_tool` 的 HTTP 请求头中附带 `X-Gateway-Skill: <skill_id>`。
- REST：在 `POST /api/invoke` 或 `POST /api/cli/exec` 的 JSON 请求体中传入 `"skill_id": "<skill_id>"`。
- CLI：运行 `gatewayctl exec -skill <skill_id> -- <gh 参数>`。

省略 `skill_id` 时沿用普通调用策略。传入未注册、已禁用或超出仓库/服务白名单的 `skill_id`，网关返回 `403 policy_denied`。

`skill_id` 属于调用方自声明标签，Hook 签名只证明请求完整性与仓库作用域，不能在密码学层面证明调用出自哪个 Skill。因此所有携带 `skill_id` 的审计事件都会在详情中标记 `skill_trust: "declared"`（信任边界分析见 [安全模型](../design/security-model.md)）。可以通过 `GET /api/events/query` 结合 `skill_id`、`protocol`、`repo_id`、`service_id`、`action` 筛选相关调用记录。

## 4. 凭据存储与响应脱敏

上游服务的 API Key、Token 和 OAuth 令牌由网关统一托管，不会写入 SQLite，也不直接暴露给 Agent。

### 存储后端与命名空间隔离

`GATEWAY_CREDENTIAL_STORE` 控制凭据持久化后端：

| 运行模式 | 默认后端 | 说明 |
| --- | --- | --- |
| macOS 桌面端（`cmd/gateway-desktop`） | `keychain` | 写入 macOS 登录钥匙串（服务名 `mcp-gateway.credentials.v2`），重启自动恢复 |
| 无界面服务端（`cmd/gateway`）及非 macOS 平台 | `memory` | 仅保存在进程内存，结合启动环境变量使用，重启后需重新设置 |

在 macOS 无界面部署中，设置 `GATEWAY_CREDENTIAL_STORE=keychain` 可显式启用系统钥匙串持久化；在任何环境下设置 `GATEWAY_CREDENTIAL_STORE=memory` 都会强制退回内存模式（适合自动化测试）。传入其他值会在启动时报错。系统钥匙串被锁定或无权访问时，网关会直接报错，不会回退到明文文件。

钥匙串账户按构建渠道与规范化数据目录共同派生（`SHA-256(channel + "\0" + canonical_data_dir)`）。Dev、Stable、独立 worktree 和临时测试目录使用各自独立的命名空间，互不干扰；升级应用但沿用同一渠道和数据目录时，已保存凭据会自动恢复。

#### 钥匙串访问控制（ACL）的信任对象

网关进程通过运行时加载的 Security.framework（`purego`，保持 `CGO_ENABLED=0` 构建）直接创建和读取钥匙串条目，条目的 ACL 只信任**创建它的程序的代码签名**：

- macOS 桌面端中网关运行在 App 进程内，信任对象是 `MCP Gateway.app`。Stable 渠道使用 Developer ID 签名，升级后签名身份不变，读取不弹窗。
- 其他程序（包括 Agent 运行的 `security find-generic-password -s mcp-gateway.credentials.v2 -w`）读取条目时会触发系统授权弹窗，而不是静默返回密钥。
- Dev 渠道与本地编译的 `cmd/gateway` 没有稳定签名，每次重新编译后程序身份改变，首次读取会弹出授权框；选择「始终允许」后在该次构建内不再弹出。Dev 渠道同样使用进程自有条目，不回退到旧方式。
- Linux 与无界面部署使用进程内存与环境变量凭据（`memory` 后端），没有钥匙串 ACL 这一层隔离：同用户进程可以读取网关进程的环境变量。

#### 从旧版条目迁移

旧版本经由 `/usr/bin/security` 写入服务名 `mcp-gateway.credentials.v1` 的条目（超过 2048 字节时分片保存并附带 SHA-256 清单）。这类条目的 ACL 信任的是 `/usr/bin/security` 本身，任何同用户进程都能静默读取。升级后启动时网关自动迁移：

1. 旧条目存在时以它为准：读出旧凭据，写入 `v2` 条目并回读比对。
2. 比对一致后先删除旧的主条目（切换点），再从最高序号开始删除旧分片条目。
3. 任何一步失败都返回错误、网关拒绝启动，不会带着旧条目继续运行。切换点之前失败时旧条目保持为数据源，下次启动重新迁移；切换点之后分片清理失败时以已校验的 `v2` 条目为准，每次启动重试清理。


远程 Streamable HTTP MCP 的浏览器 OAuth 会话（动态客户端注册信息、访问令牌和轮换后的刷新令牌）共用同一套凭据存储，按服务与端点隔离。

### `${ENV_VAR}` 引用、更新与清理

上游服务的 HTTP `headers` 和 stdio/CLI `env` 只保存环境变量占位符（例如 `{"Authorization": "Bearer ${API_TOKEN}"}` 或 `{"GH_TOKEN": "${GH_TOKEN}"}`），不保存明文密钥；`gatewayctl server add/save/patch` 会直接拒绝非 `${VAR}` 形式的明文值。

出站展开规则：

- HTTP 和 MCP 服务优先读取网关进程环境变量，未设置时再读取该服务的已保存凭据；以 `GATEWAY_` 开头的进程环境变量禁止展开，防止网关自身配置泄漏给上游。
- 受控 CLI 服务（`kind: "cli"`，例如 `gh`）只从服务凭据库读取凭据，不读取进程环境变量。
- 进程环境变量不会被自动导入到钥匙串；需要在桌面端或 CLI 中为每个引用保存一次。

更新与清除凭据：

```sh
# 查看服务引用的凭据状态（仅返回 configured/saved/environment 布尔值，不回显密钥）
gatewayctl server cred list my-service

# 从环境变量或标准输入安全写入凭据（避免密钥进入 shell 历史或 argv）
gatewayctl server cred set my-service API_TOKEN --from-env API_TOKEN
printf '%s' "$API_TOKEN" | gatewayctl server cred set my-service API_TOKEN --stdin

# 清除单个已保存凭据
gatewayctl server cred unset my-service API_TOKEN
```

在桌面端「服务 → 连接与认证配置 → 服务凭据」和 `PUT /api/servers/{id}/credentials` 中，留空不改动原值，提交空字符串或点击清除按钮则删除保存值。使用 `PUT /api/servers` 或修改 `headers`/`env` 的 `PATCH /api/servers/{id}` 移除变量引用时，以及删除服务或模型档案时，网关会在同一把凭据写锁内自动清理不再被引用的凭据；省略 `headers` 和 `env` 的 `PATCH` 请求会保留现有凭据。

修改服务的上游目标（HTTP/远程 MCP 的 `transport` 与 `endpoint`，stdio 的 `command`、`args`、`work_dir`，受控 CLI 的 `command` 与 `command_sha256`，以及 `kind`）时，网关会在同一次凭据写入中清除该服务所有未随请求重新提供的凭据，并撤销其 OAuth 会话（含进行中的授权、已保存令牌与内存中的令牌源），防止 Agent 先改指目标、再借一个无需审批的工具把密钥发往自己控制的地址。凭据清除失败时配置不会提交。响应的 `cleared_credentials` 与活动事件只记录键名。字段清单与桌面端、`gatewayctl` 提示见[上游接入指南](upstreams.md#修改上游目标会清除已保存凭据)。

### 响应脱敏与审计脱敏

每次工具调用返回结果后，网关都会先执行脱敏，再做 `fields` 字段投影：

1. 自动遮盖当前服务所有已展开的引用凭据值（含剥离 `Bearer ` 前缀的值）、所有活跃 OAuth 访问令牌，以及长度不少于 8 个字符的 header 字面量，替换为 `[redacted]`。
2. 自动把 JSON 对象中常见敏感键名（`password`、`secret`、`client_secret`、`authorization`、`api_key`、`access_token`、`refresh_token`、`token`，忽略大小写、下划线与连字符）的值替换为 `[redacted]`。
3. 在服务定义中配置 `redact_fields` 和 `redact_emails` 以覆盖业务敏感字段：

```json
{
  "redact_fields": ["user.email", "logs.customer_id"],
  "redact_emails": true
}
```

- `redact_fields` 按点分 JSON 路径匹配（自动穿透数组元素，例如 `logs` 为数组时匹配每一项下的 `customer_id`），命中字段替换为 `[redacted]`。
- `redact_emails: true` 对所有字符串值执行邮箱正则匹配，替换为 `[redacted-email]`。

脱敏无法自动识别任意业务 PII，需由服务负责人按接口结构补充 `redact_fields`。审计日志和审批单参数摘要复用同一脱敏器，并额外遮盖模型 API Key 与受控 CLI 令牌变体；审计表不保存上游工具的完整返回正文。
