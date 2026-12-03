# 上游服务接入指南

本文说明如何在 MCP Gateway 中接入并配置各类上游服务，包括 MCP 市场、本地 stdio MCP（含只读容器日志 `gateway-sshlogs`）、远程 Streamable HTTP MCP 与 OAuth、HTTP/OpenAPI 原生映射，以及受控 GitHub CLI。

凭据存储与响应脱敏配置见 [权限作用域与护栏配置](scopes-and-guardrails.md)，自动化定期同步与 Pi 沙箱维护见 [自动维护与沙箱适配](maintenance.md)，完整控制面接口定义见 [控制面 HTTP API 契约](../api/README.md)。

## 1. 服务类型总览与默认安全策略

网关支持四类上游服务：

| 服务类型 | 配置字段 | 适用场景 |
| --- | --- | --- |
| 本地进程 MCP | `kind: "mcp"`, `transport: "stdio"` | 运行本机 MCP 进程，例如 `npx`、`uvx` 包或本地二进制（如 `gateway-sshlogs`） |
| 远程 HTTP MCP | `kind: "mcp"`, `transport: "http"` | 接入远端 Streamable HTTP MCP 服务，支持静态请求头或 OAuth 2.0 登录 |
| HTTP / OpenAPI | `kind: "http"` | 手动定义 REST 工具，或导入 OpenAPI 3.0/3.1 文档自动生成原生参数映射 |
| 受控 CLI | `kind: "cli"` | 收口本机 GitHub CLI（`gh`）到固定白名单能力与统一凭据边界 |

### 新工具默认禁用

无论是同步 MCP 服务（`POST /api/servers/{id}/sync`）、导入 OpenAPI（`POST /api/servers/openapi`），还是首次注册受控 CLI，新生成的工具默认都是禁用状态（`enabled: false`），不会立刻暴露给 Agent 的 `discover_tools`。操作者需要在桌面端「服务」页面的工具白名单中勾选启用，或通过 `gatewayctl tool enable <tool_id>`、`POST /api/servers/{id}/tools` 显式放行。

对已存在的 MCP 服务重新同步时，如果某个工具的描述或 `input_schema` 发生了变化，网关也会将该工具重置为禁用，防止上游变更在未经确认的情况下生效；未变化的工具保留原有开关、标签和权限配置。

### 凭据占位符规则

上游服务的 `headers` 和 `env` 只接受 `${ENV_VAR}` 形式的环境变量引用，不保存明文密钥。调用上游时：

- 受控 CLI 服务只从网关凭据库读取凭据（不读进程环境变量）。
- 其他服务优先读取网关启动环境的同名变量，未设置时再读取按服务保存的凭据（macOS 桌面端默认存入系统钥匙串）。
- 以 `GATEWAY_` 开头的环境变量禁止从网关进程环境展开，防止上游配置误读网关自身变量。

### 修改上游目标会清除已保存凭据

已保存的凭据只发往保存时的上游目标。通过 `PUT /api/servers`、`PATCH /api/servers/{id}`、桌面端连接配置或重新导入 OpenAPI 改变以下任一目标字段时，网关会在同一次凭据写入中清除该服务的全部已保存凭据与 OAuth 会话，服务随即显示凭据缺失：

| 服务类型 | 目标字段 |
| --- | --- |
| HTTP、远程 MCP | `kind`、`transport`（按原样比较，`""` 与 `"http"` 视为不同）、`endpoint` |
| stdio MCP | `kind`、`transport`、`command`（解析为绝对路径后比较）、`args`、`work_dir` |
| 受控 CLI | `kind`、`command`、`command_sha256` |

- 名称、描述、启停、`headers`/`env` 中的引用、`redact_*`，以及当前传输方式用不到的字段（例如 HTTP 服务上的 `command`）都不属于目标，修改它们不会清除凭据。
- `PATCH /api/servers/{id}` 可在只写字段 `credentials` 中为新目标同时提供凭据值，这些键会保留新值，其余键照常清除。响应中的 `cleared_credentials` 只列出被清除的键名，`oauth_cleared` 表示 OAuth 会话已撤销。在 `kind=config` 的审计日志中，`server_credentials` 的 `delete` 事件列出移除的键名，`update` 事件列出值已更换的键名。撤销已保存的 OAuth 会话会产生 `oauth` 的 `delete` 事件。
- 桌面端在保存前提示目标变更会清除凭据；`gatewayctl server save/add/patch/import-openapi` 在写入前把同样的提示输出到 stderr，写入后列出被清除的键名。`gatewayctl` 不接受命令行参数形式的凭据值，`server patch` 的 `credentials` 只能经 `-f <文件>` 或 `-f -`（标准输入）提供。
- 修改目标后请用 `gatewayctl server cred set <id> <NAME> --from-env <NAME>` 或桌面端「服务凭据」重新填写。

## 2. 通过 MCP 市场一键安装

桌面端「服务 → 市场」标签页通过 `GET /api/market` 检索服务、通过 `POST /api/market/install` 安装服务。

内置 20 个精选服务（17 个远程 SaaS 服务，外加 Playwright、Chrome DevTools、Filesystem 3 个本地 `npx` 工具）。输入搜索关键词时，网关会同步查询官方 MCP Registry（`https://registry.modelcontextprotocol.io/v0/servers`，超时 5 秒），自动筛选支持 `streamable-http` 的远程服务以及 `npm` / `pypi` 的 stdio 包。

安装时按提示填写服务声明的 Header、Env 或命令行参数。网关自动把敏感输入转为 `${ENV_VAR}` 占位符并写入当前实例凭据库，标记需要登录（`sign_in: true`）的远程服务会自动开启 `oauth: true`，随后立即发起一次 `tools/list` 同步。

## 3. 本地进程 MCP（stdio）与 `gateway-sshlogs`

### 通用 stdio 服务配置

在桌面端「服务」页面选择「MCP Stdio 本地进程」，或通过 `PUT /api/servers` / `gatewayctl server save` 注册：

```json
{
  "id": "local-tools",
  "name": "本地工具",
  "kind": "mcp",
  "transport": "stdio",
  "command": "/absolute/path/to/mcp-server",
  "args": ["--workspace", "/absolute/path/to/workspace"],
  "work_dir": "/absolute/path/to/workspace",
  "env": {
    "API_KEY": "${MY_SERVICE_KEY}"
  },
  "enabled": true
}
```

运行与生命周期行为：

- `command` 由 Go 进程直接启动，不经过 shell；必须位于网关进程的 `PATH` 中，或填写绝对路径。使用 `npx`、`uvx` 时需确保本机已安装对应运行时，首次拉取依赖较慢时建议先在终端手动运行一次。
- 子进程只继承最小运行环境加上 `env` 中声明的变量，凭据在启动时从环境或服务凭据库展开。
- 网关会在工具同步和连续调用之间保活 stdio 进程以维持有状态会话。服务配置或凭据值改变（连接指纹变化）时，下次连接会自动关闭旧进程并重建；网关退出时关闭所有子进程。
- 子进程意外断线时，网关会清理失效会话句柄，**不会自动重试当前工具调用**，避免写操作重复执行。排查原因后可重新同步工具或再发起调用。

### 只读远端容器日志：`gateway-sshlogs`

仓库内置的 [`cmd/sshlogs/main.go`](../../cmd/sshlogs/main.go)（构建产物 `gateway-sshlogs`）是一个本地 stdio MCP 服务，利用本机已有 SSH 身份读取指定远端 Docker 容器的 stdout/stderr，无需在远端安装 agent 或开放额外端口。

将其作为 stdio MCP 服务注册，`command` 填写 `gateway-sshlogs` 的绝对路径，`args` 示例：

```json
[
  "-host", "192.0.2.10",
  "-user", "deploy",
  "-identity", "/absolute/path/to/id_ed25519",
  "-service", "backend=backend-container",
  "-service", "web=web-container"
]
```

启动参数约束：

- `-host`：必须是合法 IP 地址。
- `-user`：SSH 用户名，默认 `root`。
- `-identity`：免交互私钥的绝对路径。程序固定使用 `/usr/bin/ssh -F /dev/null` 并启用 `BatchMode=yes`、`IdentitiesOnly=yes`、`StrictHostKeyChecking=yes`、`ConnectTimeout=8`，目标主机公钥必须提前加入本机 `known_hosts`。
- `-service`：可重复，格式为 `alias=container`，声明允许查询的服务别名与容器名映射。工具参数不能覆盖主机、用户、容器映射或远端命令；容器重建改名后需更新 `-service` 并重新同步工具。

服务只暴露两个只读工具（导入后手动启用）：

- `list_log_services`：返回已配置的别名白名单，不做实时健康检查。
- `read_service_logs({service, minutes?, limit?, query?})`：远端只执行固定的 `docker logs --timestamps --since <minutes>m --tail <limit> <container>`。

限额与使用边界：

- `minutes` 默认 `15`（范围 `1` 到 `1440`，最多 24 小时），`limit` 默认 `100`（范围 `1` 到 `500` 行），单次输出上限 `512 KiB`，单次 SSH 调用超时 `20` 秒。
- `query` 最长 256 字节，只在拉回的这批 tail 日志内做本地大小写不敏感的字面子串筛选，不扫描完整历史日志。
- 返回结果会标明范围、条数与 `truncated` 标记。超出 `512 KiB` 时会截断并丢弃末尾可能不完整的最后一行。日志已轮转、为空或容器已替换时，不能据此断定服务没有报错。
- 内置脱敏会遮盖常见 JSON 敏感字段（如 `password`、`secret`、`token`、`api_key`、`authorization`、`cookie`）、Bearer Token、常见 `key=value` 文本凭据与邮箱地址，但不能保证识别所有业务敏感信息。SSH 私钥不传给模型，远端 SSH 账号本身的最小权限仍由运维方控制。

## 4. 远程 Streamable HTTP MCP 与浏览器 OAuth

远程原生 MCP 服务使用官方 MCP Go SDK 的 `StreamableClientTransport`（禁用独立 SSE 流，不跟随 HTTP 重定向）。网关**不支持旧版 HTTP+SSE transport**。

配置方式分两种：

- 静态凭据：设置 `kind: "mcp"`、`transport: "http"`、`endpoint: "https://..."`，在 `headers` 中引用凭据，例如 `{"Authorization": "Bearer ${SERVICE_TOKEN}"}`。
- OAuth 2.0 登录：设置 `oauth: true`，不要同时配置 `Authorization` 请求头（两者冲突会被服务端拒绝）。

### 交互式浏览器 OAuth 2.0 + PKCE + DCR

开启 `oauth: true` 的远程服务（包含从 MCP 市场安装的需登录 SaaS 服务）在同步（超时 5 分钟）或调用遇到未授权响应时，自动进入浏览器登录流程：

1. 网关在 `127.0.0.1:0` 临时回环端口启动回调服务，支持 PKCE 和动态客户端注册（DCR）。
2. 网关校验上游返回的授权 URL，只允许 `https`（或本机回环 `http`），然后调用系统浏览器打开登录页。
3. 授权完成后，客户端注册信息、access token 与 refresh token 按 `oauth/<server_id>/<sha256(endpoint)>` 隔离存入当前实例的凭据存储，不写入 SQLite。
4. macOS 桌面端默认使用系统钥匙串，重启后自动恢复会话；令牌到期时自动刷新并将轮换后的新令牌写回存储。如果上游返回 `invalid_grant` 或 `invalid_client`，网关会清除失效会话并提示重新登录；临时网络错误则保留会话供重试。内存模式（无界面部署默认）重启后需要重新授权。

在无图形界面的远程主机上，可以使用 `gatewayctl server oauth start/complete` 或 `server oauth login` 完成两步授权，操作见 [连接客户端与命令行使用](clients-and-cli.md)。

### Supabase OAuth 真实链路诊断

排查远程 OAuth 发现、DCR 或令牌交换问题时，可手动运行 Supabase 诊断测试（需在浏览器中完成登录，最多等待 5 分钟）：

```sh
GATEWAY_DIAG_SUPABASE=1 go test ./internal/upstream -run '^TestDiagnosticSupabaseOAuth$' -v -count=1 -timeout=6m
```

该测试使用完全独立的内存会话，不读取也不覆盖应用已保存的 OAuth 凭据，且只调用 `tools/list`。终端只记录请求主机、路径、HTTP 状态码、耗时和工具数量，不打印任何请求头、查询参数、响应体或令牌。

## 5. HTTP API 与 OpenAPI 3.0/3.1 原生映射

添加 `kind: "http"` 服务时，`endpoint` 作为所有工具路径的基地址，出站请求不跟随重定向，响应体大小上限为 8 MiB。

### 手动定义 HTTP 工具

通过 `PUT /api/tools` 或桌面端手动添加的工具：

- `GET` 和 `DELETE` 将参数编码到 URL query string（非字符串值按 JSON 序列化）。
- `POST`、`PUT`、`PATCH` 将参数编码为 JSON 请求体并设置 `Content-Type: application/json`。
- 服务级 `headers` 只接受 `${ENV_VAR}` 占位符，例如 `{"Authorization": "Bearer ${API_TOKEN}"}`，出站时由网关从环境或凭据库展开。

### 导入 OpenAPI 3.0/3.1 与原生参数映射

可通过桌面端「服务 → OpenAPI / Swagger 导入」、`gatewayctl server import-openapi` 或 `POST /api/servers/openapi` 直接从 OpenAPI 文档生成服务与工具：

- 文档格式与限制：支持 JSON 和 YAML 格式的 OpenAPI 3.0 与 3.1，文档大小上限 `4 MB`，单次最多生成 `200` 个操作（超出时在 `POST /api/servers/openapi` 请求中通过 `operation_ids` 指定子集）。支持文档内局部 `$ref`（`#/...`），拒绝外部 `$ref`、`TRACE` 方法以及 multipart 等未支持的媒体类型，遇到不支持的写法直接报错，不静默降级。
- 基地址解析：未显式传入 `endpoint` 时，网关读取文档的 `servers[0].url` 并展开变量默认值。从远程 URL 导入时，相对路径以文档 URL 为基准解析（省略 `servers` 时取站点根路径）；粘贴或本地文件导入必须具备绝对地址，或显式提供基地址。
- 原生参数映射（[`internal/upstream/http_mapping.go`](../../internal/upstream/http_mapping.go)）：
  - `path`：替换路径模板参数并执行路径转义，拒绝 `.` 和 `..` 相对片段。
  - `query`：支持 `form`、`spaceDelimited`、`pipeDelimited` 和 `deepObject` 序列化。
  - `header`：支持标量、数组与对象参数，禁止覆盖 `Authorization`、`Proxy-Authorization`、`Host`、`Cookie`、`Connection`、`Content-Length`、`Content-Type`。
  - `cookie`：支持标量与 explode 数组/对象参数。
  - `body`：JSON 请求体，自动设置 `Content-Type: application/json`。
- 状态码与 Schema 校验：响应按精确状态码、状态类（如 `2XX`）、`default` 的顺序匹配 OpenAPI 声明的响应定义，支持 `application/json`、`text/plain`（包装为 `{"text": ...}`）和 `empty`。若响应定义附带 JSON Schema，网关会校验返回体；未声明的状态码或 Schema 不符都会报错。

如果希望跟踪文档变更并定时或通过 Webhook 自动更新工具，见 [自动维护与沙箱适配](maintenance.md)。

## 6. 受控命令行服务（GitHub CLI）

网关内置了 `kind: "cli"` 服务类型，用来把本机 GitHub CLI（`gh`）收口到固定白名单能力中，避免 Agent 进程直接持有 `GH_TOKEN`。二进制快照隔离、设备号/inode 校验与完整信任边界说明见 [安全模型与信任边界](../design/security-model.md)。

### 注册、固定二进制与保存凭据

1. 通过 `PUT /api/servers` 或 `gatewayctl server save -f gh.json` 注册服务（`gatewayctl exec` 默认服务 ID 为 `gh`）：

```json
{
  "id": "gh",
  "name": "GitHub CLI",
  "kind": "cli",
  "command": "gh",
  "env": {
    "GH_TOKEN": "${GH_TOKEN}"
  },
  "enabled": true
}
```

   受控 CLI 服务只允许设置 `command` 和 `env: {"GH_TOKEN": "${GH_TOKEN}"}`，不能填写 `args`、`headers`、`endpoint`、`transport` 或 `oauth`。保存时网关会解析 `command` 的符号链接得到真实绝对路径，计算并保存 `command_sha256`，同时自动生成 8 个默认禁用的工具。这 8 个工具受保护，只能通过 `PATCH` 启停，单独删除会返回 `400 cli_tool_protected`。

2. 将 GitHub 令牌写入网关凭据库（受控 CLI 不读取网关进程环境变量）：

```sh
gatewayctl server cred set gh GH_TOKEN --from-env GH_TOKEN
```

3. 启用需要的工具：

```sh
gatewayctl tool enable gh.pr.list
gatewayctl tool enable gh.pr.view
```

   也可以通过桌面端或 `POST /api/servers/gh/tools` 批量启用。

### 8 个固定能力与参数约束

网关不直接执行任意原始 `argv`，而是把参数解析并校验后按固定模板渲染执行。所有操作都必须显式提供 `OWNER/REPO`，不在白名单内的命令或参数会返回 `cli_command_denied`，单次 stdout 上限 `512 KiB`：

5 个只读工具（返回固定 JSON 字段）：

- `pr.list`：支持 `--state` / `-s`（`open`、`closed`、`merged`、`all`，默认 `open`）与 `--limit` / `-L`（默认 `30`，上限 `50`）。
- `pr.view`：按 PR 编号读取标题、正文、状态与链接。
- `issue.list`：支持 `--state` / `-s`（`open`、`closed`、`all`，默认 `open`）与 `--limit` / `-L`（默认 `30`，上限 `50`）。
- `issue.view`：按 Issue 编号读取标题、正文、状态与链接。
- `repo.view`：读取仓库元信息（`OWNER/REPO` 可直接作位置参数或用 `-R`）。

3 个写入工具：

- `issue.comment`：需提供编号与 `--body` / `-b`（最长 65536 字节）。
- `pr.comment`：需提供编号与 `--body` / `-b`（最长 65536 字节）。
- `pr.merge`：需提供编号，并从 `--squash`、`--merge`、`--rebase` 中选定一种方式。

### 通过 `gatewayctl exec` 调用

```sh
gatewayctl exec -- pr view 42 -R owner/repo
gatewayctl exec -skill release -- pr merge 42 -R owner/repo --squash
```

`gatewayctl exec` 底层调用 `POST /api/cli/exec`（这 8 个工具同样可以通过 MCP `invoke_tool` 或 `gatewayctl call gh.pr.view` 调用）。需要为写入操作配置人工审批、通过 `-approval=<id>` 重试，或配置 `-skill` 对应的 Skill 准入规则时，见 [权限作用域与护栏配置](scopes-and-guardrails.md)。

### 升级本机 `gh` 后的校验更新

每次执行前，网关都会比对 `gh` 二进制路径与已保存的 `command_sha256`。如果本机升级或替换了 `gh`，调用会立刻被拦截并返回 `cli_binary_changed`。确认新二进制来源可信后，计算其 SHA-256 并在更新服务定义（`PUT /api/servers` 或 `PATCH /api/servers/gh`）时显式提交新的 `command_sha256`，即可恢复执行。

新的 `command_sha256` 或 `command` 属于上游目标变更（见[修改上游目标会清除已保存凭据](#修改上游目标会清除已保存凭据)），网关会同时清除已保存的 `GH_TOKEN`。更新后重新写入：

```sh
gatewayctl server cred set gh GH_TOKEN --from-env GH_TOKEN
```
