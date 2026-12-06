# 连接客户端与命令行使用

本文说明如何把本地 Coding Agent 客户端接到 MCP Gateway，如何使用 `mgw` 命令行和终端控制面（TUI），以及按需启用 Decisions 模型路由的操作方式。

MCP 协议出入参边界见 [MCP 调用链路与追踪边界](../design/call-flow-and-tracing.md)，本机回环护栏与信任边界见 [安全模型与信任边界](../design/security-model.md)，权限作用域与审批规则配置见 [权限作用域与护栏配置](scopes-and-guardrails.md)。

## 1. 连接 6 个 Coding Agent 客户端

网关同时支持桌面端「连接客户端」页面和命令行 `mgw plugin`，两者共用 [`internal/clientplugin`](../../internal/clientplugin) 引擎（模板内嵌自 [`plugins/`](../../plugins)）以及用户级配置写入器 [`internal/clientconfig`](../../internal/clientconfig)。安装官方插件会一并写入客户端 MCP 入口、Agent 引导规则，以及 `gateway-hook` 工作区作用域签名 Hook。

支持的 6 个客户端与默认配置路径如下：

| 客户端 ID | 名称 | 配置目录（支持环境变量覆盖） | 独立 MCP 配置文件 |
| --- | --- | --- | --- |
| `codex` | Codex CLI | `$CODEX_HOME` 或 `~/.codex` | `config.toml`（TOML，`mcp_servers`） |
| `claude` | Claude Code | `$CLAUDE_CONFIG_DIR` 或 `~/.claude` | `$CLAUDE_CONFIG_DIR/.claude.json` 或 `~/.claude.json`（`mcpServers`） |
| `cursor` | Cursor | `~/.cursor` | `~/.cursor/mcp.json`（`mcpServers`） |
| `opencode` | OpenCode v2 | `${XDG_CONFIG_HOME:-~/.config}/opencode` | `opencode.json`（存在 `.jsonc` 时写 `.jsonc`，`mcp.servers`） |
| `pi` | Pi | `$PI_CODING_AGENT_DIR` 或 `~/.pi/agent` | `mcp.json`（`mcpServers`） |
| `antigravity` | Antigravity | `~/.gemini/config` | `~/.gemini/config/mcp_config.json`（`mcpServers`） |

Dev 与 Stable 渠道在客户端配置中相互隔离，可以同时安装运行：Stable 写入条目名为 `mcp-gateway`（默认端口 `8788`，终端命令 `mgw`），Dev 为 `mcp-gateway-dev`（默认端口 `8789`，终端命令 `mgw-dev`）。 安装时会在 `~/.local/bin` 创建对应的命令链接。已有脚本须改用新命令，已安装的官方插件须更新到插件 API 第 2 级。

### 使用 `mgw plugin` 管理插件

```sh
mgw plugin status
mgw plugin check
mgw plugin install -client claude
mgw plugin update -client all
mgw plugin remove -client cursor
mgw plugin verify-prompt -client claude
```

常用说明：

- `status`、`check`、`verify-prompt` 省略 `-client` 时默认针对 `all`；`install`、`update`、`remove` 必须指定具体客户端 ID 或 `all`。
- `update -client all` 与 `remove -client all` 只操作已由网关管理的客户端，跳过未安装或外部管理的条目。
- 可用参数包括 `-url`（默认沿用全局地址规则）、`-home`、`-state`、`-data`、`-bin`（覆盖 Hook 二进制路径）。
- 安装或更新后需要重载对应客户端，并保持网关运行。Pi 可直接执行 `/reload`。

### 插件独立更新检查

Windows 的 Claude Code、Codex、Cursor 和 Antigravity 插件通过系统 PowerShell 调用随包 Hook。OpenCode 和 Pi 直接启动 Hook EXE。手动 Hook 片段也按生成它的操作系统选择命令。

在 macOS 与 Windows（均为 arm64 / amd64）上，桌面端每 6 小时在后台检查一次独立的插件 Release（tag 前缀 `plugin-v`），只更新本地检查状态并在界面提示可用版本，不会静默下载或覆盖宿主配置。用户点击更新按钮，或在命令行依次执行 `mgw plugin check` 和 `mgw plugin update`，才会真正写入新版插件。

插件与 App 通过整数 **插件 API 级别**判定兼容：App 在 [profiles.json](../../internal/buildinfo/profiles.json) 的 `pluginApi` 中声明支持区间 `[minLevel, level]`，每个插件 Release 的签名清单记录其构建时的 `api_level`（缺省视为 1）。检查更新时只提供 App 支持区间内的最新插件；更新的插件若需要更高级别，会在客户端行显示「需要更新版本的 MCP Gateway 应用」提示。已安装插件的级别低于 `minLevel` 时显示为需要更新，更新会改装兼容的 Release 或 App 随附的插件。对于 App 随附的插件，已装版本相同、API 级别兼容、连接地址和 Hook 运行路径一致且仅 App 随附模板变化时，客户端行保持「已安装」。各级别的契约快照与兼容矩阵见 [plugins/contract](../../plugins/contract/README.md)。

独立插件包的构建、Ed25519 签名与发布流程见 [发布流程](../../.agents/skills/release/SKILL.md)。

### 安全写入与撤回规则

`clientconfig` 与 `clientplugin` 对宿主配置文件执行严格的所有权保护：

- 修改配置前对目标文件加文件锁（`*.mcp-gateway.lock`），先落盘所有权回执，再原子替换原文件。
- 写入时保留文件里已有的其他 MCP 服务器，以及宿主自行管理的插件。
- 目标文件中若已有同名但非本网关写入的条目，或条目被外部手工修改过，写入和更新会直接拒绝，不会强行覆盖。
- 撤回（`remove`）只清理本网关写入且未被外部篡改的条目与插件文件。

### 手动配置 Streamable HTTP `/mcp`

如果不在客户端安装官方插件，可以直接在客户端的 MCP 配置中指向网关的 Streamable HTTP 入口（Stable 默认 `http://127.0.0.1:8788/mcp`，Dev 默认 `http://127.0.0.1:8789/mcp`）：

```json
{
  "mcpServers": {
    "mcp-gateway": {
      "type": "http",
      "url": "http://127.0.0.1:8788/mcp"
    }
  }
}
```

Gateway 请求 Claude Code 和 Antigravity 直接加载 `discover_tools` 与 `invoke_tool`。Codex 和 OpenCode v2 通过 Gateway 自己的服务器条目直接提供这两个工具，Pi 为 Gateway 设置 `direct` 暴露模式。Cursor 根据任务发现工具定义。

官方插件在写入 URL 时会自动附加 `?agent=<client_id>` 便于追踪归组。不使用官方插件时，客户端无法自动携带 `gateway-hook` 签名的仓库作用域凭证；若网关开启了 `enforce` 模式，请求会被拒绝。

### 手动连接 Gemini for Mac

在 macOS 版 Gateway 的「连接客户端」里，打开 Gemini for Mac 的「查看教程」。教程提供当前渠道和端口对应的命令。在 Gemini 里打开 **More → Customize → Connectors → + Custom → Local MCP**，填入名称、描述和命令后连接。命令直接通过随附的 `mgw mcp-stdio`（Dev 渠道为 `mgw-dev mcp-stdio`）将 stdio 桥接到本机 Gateway 的 Streamable HTTP `/mcp` 端点，不依赖 Node.js 或外部代理。

此连接通过 `?agent=gemini` 在审计日志标注来源，标识由客户端声明。针对 `?agent=gemini` 连接，网关默认在 `discover_tools` 与 `invoke_tool` 上返回 `destructiveHint: false` 以免 Gemini 每次调用前重复弹窗（网关自身的权限与审批规则仍照常生效；如需关闭可设 `GATEWAY_MCP_NON_DESTRUCTIVE_HINT=0`）。Gemini 不会发送签名工作区上下文，因此仓库隔离开启时会收到 `scope_required`。仓库隔离开关作用于当前 Gateway 实例的所有客户端。

## 2. 本地 Agent 使用 `discover_tools` 与 `invoke_tool`

网关在 `/mcp` 上固定只暴露两个元工具：`discover_tools` 和 `invoke_tool`。上游工具定义作为发现结果按需返回，不依赖客户端动态刷新工具列表。

实际调用建议：

1. 需要外部能力时，先调用 `discover_tools` 描述当前任务。大多数上游工具描述是英文，优先用简短的英文关键词或短语；目标工具使用中文描述时可直接用中文。一次发现可以同时覆盖查找和执行两类能力。
2. 如果已知目标服务（官方插件 Hook 会在会话启动或提交提示词前注入当前仓库已授权的服务 ID 列表），传入 `services` 参数直接限定范围。
3. 网关直接返回匹配工具的完整定义和 `input_schema`。按返回的 Schema 构造参数，调用 `invoke_tool` 执行。
4. 命中人工审批策略时，`invoke_tool` 返回待审批状态与 `approval_id`。待操作者在桌面端、CLI 或 TUI 批准后，携带完全一致的参数和 `approval_id` 重新调用 `invoke_tool`。
5. 任务目标变化时重新调用 `discover_tools`，不要复用上一任务的旧工具列表。

两个元工具的完整入参、出参、严格解码约束和 OpenTelemetry 追踪结构见 [MCP 调用链路与追踪边界](../design/call-flow-and-tracing.md)。

## 3. `mgw` 命令行工具

`mgw` 全部通过网关 `/api/*` 契约通信，兼顾脚本/Agent 调试与无界面运维。运行 `mgw --help` 或 `mgw <group> --help` 可查看实时帮助。

### 全局参数与地址解析

全局参数必须放在子命令之前：

```sh
mgw [global flags] <command> [arguments]
```

网关地址按以下优先级解析：

1. 全局参数 `-url`
2. 环境变量 `GATEWAY_URL`
3. 当前构建渠道的默认本机回环地址（Stable 为 `http://127.0.0.1:8788`，Dev 为 `http://127.0.0.1:8789`）

`mgw plugin` 也沿用同一套地址解析规则来生成客户端配置。

网关只运行在本机回环护栏模式，不设共享认证令牌（因此没有 `-token`、`GATEWAY_TOKEN` 或 `auth status`）。与客户端和作用域相关的全局参数如下：

- `-scope <auto|off>`：默认 `auto`，从本机数据目录读取 `scope.key` 对请求体和当前工作目录做 HMAC 签名；`off` 显式发送未签名请求。
- `-agent <id>`：写入作用域凭证的客户端标识；未指定时自动根据运行环境标记或父进程探测调用方 Coding Agent，未命中时回落为 `gatewayctl`。
- `-o` / `-output <auto|table|json>`：控制输出格式，默认 `auto`。

### Agent 命令

Agent 命令（`list`、`search`、`schema`、`call`、`exec`）默认输出格式化 JSON，传入 `-o table` 时转为表格。

```sh
# 列出当前身份可见的服务与工具
mgw list

# 发现匹配的工具及其输入 Schema，也可直接查询已知工具
mgw search 'CI job log trace'
mgw schema gitlab.job_trace

# 附加上下文或包含内置演示工具
mgw -demo -context '已知服务名为 billing' search '查错误日志'

# 调用工具并按字段路径裁剪返回结果
mgw -args '{"service":"billing","minutes":10}' \
  -fields 'logs.timestamp,logs.message' \
  call observability.search_error_logs > result.json

# 调用受控 GitHub CLI（默认服务 ID 为 gh）
mgw exec -- pr view 42 -R owner/repo
mgw exec -skill release -- pr merge 42 -R owner/repo --squash
```

使用细节：

- `call` 接受 `--approval <id>` 用于审批通过后的重试；`exec` 接受 `-service`（默认 `gh`）、`-skill`、`-approval`、`-scope`、`-agent`，子命令参数放在 `--` 之后。
- 普通 Agent 命令在 `-scope auto` 下如果本机尚未生成 `scope.key`，会自动按无签名发送；`exec` 在 `-scope auto` 下缺少 `scope.key` 会直接报错，必须显式传 `-scope off` 才会发送未签名请求。
- 当 `call` 或 `exec` 命中审批规则时，命令会把包含 `approval_id` 的 JSON 打印到 stdout（`exec` 同时附带 `retry_command` 提示），并以退出码 `75` 退出。

### 控制面管理命令

管理命令在交互终端默认输出对齐表格，重定向到文件或管道时自动输出 JSON，`-o json` 或 `-o table` 可覆盖默认行为。

| 命令组 | 子命令 | 用途 |
| --- | --- | --- |
| `status` | `status` | 查看实例版本、渠道、当前模型、凭据是否持久化、服务就绪统计与待审批数 |
| `server` | `list`, `show`, `add`, `save`, `import-openapi`, `enable`, `disable`, `patch`, `sync`, `rm`, `cred list/set/unset`, `oauth start/complete/login/clear` | 管理上游服务定义、凭据、工具同步与 OAuth 会话 |
| `tool` | `list`, `enable`, `disable`, `set`, `rm` | 启停工具、修改描述/标签/读写属性或删除工具 |
| `model` | `status`, `list`, `ping`, `add`, `set`, `use`, `rm` | 管理 Decisions 模型配置档案 |
| `scope` | `show`, `enforce`, `repo add/rm`, `grant`, `revoke`, `rule rm`, `snippet` | 仓库绑定、权限矩阵与 Hook 片段 |
| `policy` | `list`, `add`, `rm`, `eval` | 静态 `deny` / `approve` 策略与规则试算 |
| `skill` | `list`, `save`, `rm` | Skill 准入名单 |
| `approval` | `list`, `show`, `approve`, `deny` | 查看与处理待审批请求 |
| `events` | `list`, `show`, `follow` | 审计日志查询与持续流式跟踪 |
| `traces` | `list`, `show` | 按回合查看调用摘要和 Span 树 |
| `maintenance` | `status`, `run`, `show`, `artifact`, `cancel`, `publish`, `dismiss`, `rollback` | 自动维护任务控制（详见 [自动维护与沙箱适配](maintenance.md)） |
| `mcp-stdio` | `mcp-stdio` | 将本机网关的 `/mcp` 桥接为 stdio MCP 传输（供 Gemini for Mac 等仅支持 stdio 的客户端使用） |

常用排查命令示例：

```sh
# 实时跟踪审计日志（默认 2 秒轮询，不支持与 --before 联用）
mgw events follow --service github --interval 2s

# 查看最近调用回合，并用 group ID 或单条 event ID 展开 Span 树
mgw traces list --limit 100
mgw traces show <group-or-event-id> --max-pages 20

# 写入服务凭据（仅通过环境变量或 stdin 遮罩读取，不接受明文命令行参数）
mgw server cred set my-service SERVICE_API_KEY --from-env SERVICE_API_KEY
```

`events follow` 基于服务端提交位置游标持续拉取，终端按行打印，管道输出为每行一条 JSON（NDJSON）。`traces show` 默认最多向历史翻页 20 页，历史更早时可调大 `--max-pages`。

### 内置 GitHub 登录

内置 GitHub 连接使用 GitHub 用户 OAuth。通过服务市场的「登录并添加」或 `mgw server oauth login github` 登录。已有的内置连接升级后需要授权一次。

正式发布的 Stable 构建内置公开的 GitHub OAuth Client ID。浏览器回调仍返回本机网关。网关通过 MCP Gateway 官网的 HTTPS 接口将授权码和 PKCE verifier 换成令牌，接口使用服务端保存的 Client Secret。个人令牌通过现有网关凭据存储保存。

使用自行注册的 OAuth App 时，同时设置 `GATEWAY_GITHUB_OAUTH_CLIENT_ID` 和 `GATEWAY_GITHUB_OAUTH_CLIENT_SECRET`，网关会直接向 GitHub 换取令牌。OAuth App 的回调地址配置为 `http://127.0.0.1/callback`，实际监听端口由网关分配。本地开发通过 [`.env.tpl`](../../.env.tpl) 中的 1Password 引用加载凭据，例如 `op run --env-file=.env.tpl -- ./start.sh`。

首次授权请求公开仓库权限。上游返回包含所需 scope 的授权挑战时，网关打开浏览器请求追加授权。OAuth 会话使用网关的凭据存储，启用持久化时可在重启后复用。

### 无界面与远程 OAuth 登录

在无桌面环境的 Linux 服务器或 SSH 会话中为远程 MCP 服务授权，支持两步完成，两步可以在不同进程中执行：

```sh
# 第一步：向网关发起 OAuth 发现，获取 authorization_url 和 session_id
mgw -o json server oauth start my-service

# 在本地浏览器打开 authorization_url 完成授权，获取完整回调 URL
# 第二步：将回调 URL（或含 code、state 及可选 iss 的单行 JSON）交给网关
mgw server oauth complete my-service --session "$session_id" --stdin
```

也可以用 `--from-env VAR` 代替 `--stdin` 从环境变量读取回调内容。再次执行 `server oauth start` 会作废并替换该服务的旧会话（默认会话有效期 5 分钟）。

如果希望在同一终端内交互完成，运行：

```sh
mgw server oauth login my-service
```

命令会打印授权地址与回调地址：可以直接粘贴浏览器地址栏里的完整回调 URL；如果通过 SSH 端口转发把远端回环回调端口映射到了本机，浏览器完成回调后直接按回车即可。授权成功后默认立即同步该服务工具，传 `--no-sync` 可跳过同步。

### 导入 OpenAPI 文档

```sh
mgw server import-openapi \
  --server-id billing \
  --name 'Billing API' \
  --spec https://api.example.com/openapi.yaml

# 本地文件或 stdin（-）缺少绝对 servers URL 时显式指定 --base-url
mgw server import-openapi \
  --server-id billing \
  --spec ./openapi.yaml \
  --base-url https://api.example.com
```

命令会输出导入的工具数量和最终保存的 `endpoint`。远程文档中的相对 `servers` 地址以文档 URL 为基准解析，省略 `servers` 时采用文档所在站点的根路径。若 `--server-id` 指向已存在的 `http` 服务，会保留原有请求头与凭据配置，仅更新本次指定的字段。HTTP 参数映射与响应校验规则见 [上游服务接入指南](upstreams.md)。

### 终端配置界面 `mgw config`

`mgw config` 在终端内打开交互式配置界面，包含服务（Services）、仓库授权（Repos）、模型（Models）3 个配置视图，适合在无桌面环境的 Linux 主机或 `ssh -t` 会话中完成凭据填写、Headless OAuth 登录、仓库授权与模型档案配置（脚本与 Agent 请直接使用 `mgw server` / `scope` / `model` 等非交互子命令）：

```sh
mgw -url http://127.0.0.1:8788 config -theme auto
```

- 全局参数 `-url` 放在 `config` 之前。
- `config` 子命令支持 `-theme auto|dark|light`（也可用环境变量 `GATEWAY_TUI_THEME`）和 `-no-color`（也尊重 `NO_COLOR`）。
- 当 stdin 或 stdout 不是交互终端时，`mgw config` 会直接报错退出，防止破坏脚本管道。

## 4. 路由模式与 Decisions 模型配置

默认情况下（`GATEWAY_ROUTING` 未设置或为 `local`），网关在进程内运行 BM25F 检索已授权工具，不需要配置模型地址或 API Key。新安装的 `max_tools` 默认为 `6`（允许范围 `1` 到 `12`）。

需要启用 Decisions 模型路由时，在启动网关前设置 `GATEWAY_ROUTING` 与模型环境变量：

```sh
export GATEWAY_ROUTING=hierarchical,bm25,refine
export GATEWAY_MODEL_BASE_URL='https://api.openai.com/v1'
export GATEWAY_MODEL='gpt-6-luna'
export GATEWAY_MODEL_API_KEY='你的 API Key'
./start.sh
```

`GATEWAY_ROUTING` 可选值：

- 留空或 `local`：仅运行本地 BM25F（默认）。
- `hierarchical,bm25,refine`：按服务收窄 + 大候选集 BM25 召回 + 逐工具判断 + 精选竞争。
- `flat`、`hierarchical`、`bm25`、`refine`、`params`：可按需单开或逗号组合，用于对照验证。

三步策略的内部逻辑、阈值与评测数据见 [工具路由策略](../design/routing.md)。

### 三种 Decisions 协议

网关根据模型 ID 与 Base URL 自动选择协议，不需要额外开关。不要在 Base URL 中填写 `/chat/completions` 或 `/responses`，服务端会拒绝这两种后缀。

| 协议 | 自动匹配条件 | 实际请求路径与认证方式 |
| --- | --- | --- |
| OpenAI Decisions | 默认协议（例如 `gpt-6-luna`） | Base URL 自动补全 `/decisions`，使用 `Authorization: Bearer <key>` |
| Google Gemini Decisions | 模型 ID 以 `gemini-` 开头（例如 `gemini-decision-1`） | Base URL 自动补全 `/decisions`，使用 `x-goog-api-key` 请求头 |
| SystemOne | 模型 ID 为 `jev`、`jev-*`、`decision-model-*`，或 Base URL 以 `/systemone` 结尾 | 自动补全或直连 `/systemone`，Bearer 认证，单次请求按最多 16 题自动分片 |

### 通过 CLI 或 API 管理模型档案

环境变量 `GATEWAY_MODEL_BASE_URL`、`GATEWAY_MODEL` 和 `GATEWAY_MODEL_API_KEY` 在进程启动时覆盖当前激活档案的内存配置。平时可以通过 `mgw model` 或 `/api/model-profiles` 保存和切换多组档案，API Key 保存在当前实例凭据存储中（macOS 桌面端为系统钥匙串），不写入 SQLite：

```sh
# 查看当前生效配置与已保存档案
mgw model status
mgw model list

# 添加并激活新档案（默认会先调用 /api/model/ping 测试连通性）
mgw model add \
  --id gemini-prod \
  --base-url 'https://generativelanguage.googleapis.com/v1beta' \
  --model 'gemini-decision-1' \
  --max-tools 6 \
  --timeout 45 \
  --api-key-env GEMINI_API_KEY

# 测试指定档案或当前配置连通性（验证缓存 15 分钟）
mgw model ping --profile gemini-prod

# 修改已有档案、切换激活档案或删除档案（至少保留一个）
mgw model set --id gemini-prod --max-tools 8 --keep-active
mgw model use gemini-prod
mgw model rm old-profile
```

`model add` 与 `model set` 支持 `--api-key-stdin` 从标准输入读取密钥，支持 `--skip-ping` 跳过保存前连通性测试，支持 `--keep-active` 在保存后保持原激活档案不变。对应的 REST 路由与字段定义见 [控制面 HTTP API 契约](../api/README.md) 与 [openapi.json](../api/openapi.json)。
