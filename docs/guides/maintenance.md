# 自动维护、Pi 沙箱与 Webhook

自动维护机制用于持续同步上游服务接口变更，并保证新旧工具切换可验证、可审核、可回退。Go 后端负责来源快照、定时与 Webhook 调度、独立验收、发布与回退；只有声明式导入无法覆盖的定制适配才交给 Pi RPC 编码 Agent。

所有 `/api/maintenance/*` HTTP 路由、参数与响应结构以 [控制面 HTTP API 契约](../api/README.md) 和 [`openapi.json`](../api/openapi.json) 为准，本文只说明配置方法、运行规则与运维排障。命令行下可通过 `mgw maintenance status|run|show|artifact|cancel|publish|dismiss|rollback` 操作维护任务。

## 1. 选择来源格式

自动维护只支持已注册的非演示 `http` 或 `mcp` 服务（受控 `cli` 服务的工具由网关内置维护，演示服务不可配置）。上游服务的凭据需使用 `${ENV_VAR}` 引用，配置方式见 [仓库作用域、策略审批与凭据护栏](scopes-and-guardrails.md)。

维护配置中的 `format` 决定工具定义的生成方式：

| `format` | 适用服务 | 执行方式 | 适用场景 |
| --- | --- | --- | --- |
| `openapi` | `http` | 确定性解析，不启动 Pi 或代码容器 | 标准 OpenAPI 3.0 / 3.1 文档（JSON 或 YAML） |
| `native` | `mcp` | 确定性同步上游 `tools/list`，不调用模型 | 原生 MCP 工具目录自动跟进（`format` 与 `instructions` 均为空时的默认模式） |
| `pi` | `http`、`mcp` | 在 Docker 沙箱中运行 Pi RPC 编码 Agent | 动态路径拼接、复杂参数或 CI/日志转换脚本，或按 `instructions` 改写原生 MCP 描述与标签 |

格式约束：

- `openapi` 支持本地 `$ref`、path/query/header/cookie 参数、JSON 请求体以及 JSON/文本/空响应，可通过 `operation_ids` 白名单只导入需要的接口。外部 `$ref`、multipart、TRACE 方法或不支持的参数序列化会明确报错，不会静默丢弃。配置多个来源文档时，OpenAPI 只解析第一个文档，不合并多份规格。
- `native` 支持用 `operation_ids` 筛选上游 MCP 工具名，并沿用上游的 `readOnlyHint` 注解。
- `pi` 用于 `mcp` 服务时可以优化描述与标签，但工具名和 `input_schema` 仍必须与上游实时 `tools/list` 完全一致，否则校验阶段会拒绝。维护模型与网关路由模型相互独立，默认读取本机 `pi` 的模型与登录配置，也可以在单个维护来源中通过 `provider` 和 `model` 覆盖（填写 `provider` 时必须同时填写 `model`）。

## 2. 来源配置、调度与 Webhook

### 来源输入类型

每个维护来源可以组合本地文件、直接 URL 或 Git 仓库（单个文件或 URL 上限 2 MB，所有参考资料合计上限 8 MB，`files` 与 `urls` 合计最多 32 项）：

- 本地文件（`files`）：必须填写存在的普通文件绝对路径。
- 直接 URL（`urls`）：仅接受 HTTP `200` 响应，**不跟随重定向**。
- Git 仓库（`repository`）：填写 `url`（本地绝对路径或 `https://`/`http://`/`ssh://`，HTTP/HTTPS 地址不允许内嵌密码）、`ref`（分支名或 commit SHA）和最多 32 个不含 `..` 的仓库相对文件路径 `files`。网关在 `<data>/maintenance/repositories/<hash>` 下维护独立的 bare 缓存并执行浅拉取（`--depth=1 --no-tags --no-recurse-submodules`，关闭 Git hooks），不修改用户的本地 checkout；仓库认证使用本机 Git credential helper 或 SSH 配置。

本地 OpenAPI 来源配置示例（通过 `PUT /api/maintenance/sources` 或桌面端「服务 → 自动维护」保存）：

```json
{
  "server_id": "gitlab",
  "format": "openapi",
  "files": ["/absolute/path/to/mcp-gateway/examples/gitlab-openapi.yaml"],
  "urls": [],
  "operation_ids": ["pipelines", "jobs", "job_trace"],
  "enabled": true,
  "auto_publish": true,
  "interval_minutes": 60,
  "timeout_seconds": 900
}
```

若改用 Git 仓库并开启 Webhook 事件，可将 `files` 替换为 `repository`：

```json
{
  "repository": {
    "url": "https://git.example/team/api.git",
    "ref": "main",
    "files": ["openapi.yaml"],
    "project": "team/api",
    "events_enabled": true,
    "webhook_secret_env": "SOURCE_WEBHOOK_SECRET"
  }
}
```

### 定时调度与任务队列

- 调度器每 15 秒扫描一次到期来源和待派发的 Webhook 事件。`interval_minutes` 允许范围 1–43200 分钟，`timeout_seconds` 允许范围 30–3600 秒。
- 每个服务同一时刻最多只允许一个 `queued` 或 `running` 任务，当前所有维护任务全局串行执行。
- 内容指纹去重：非强制执行（`force: false`）时，如果来源文档、服务配置、维护配置、独立验收用例和路由指纹与最近一次已验证或已发布版本一致，任务会直接以 `no_change` 结束，不重复调用 Pi。
- 任务目录保存在 `<data>/maintenance/<run-id>`，状态与哈希持久化在 SQLite 中。产物和历史目前不会自动清理，同一个数据目录只允许运行单个网关进程。网关重启后，待派发的 Webhook 事件会继续执行，中断时处于 `running` 的任务会被标为 `interrupted`。

### 签名 Webhook 触发

当来源开启 `repository.events_enabled: true` 并配置了 `project`、`ref` 与 `webhook_secret_env`（从网关进程环境读取密钥，不与上游服务凭据混用）后，可向以下回调路径投递事件（单次请求体上限 256 KiB）：

```text
POST /api/maintenance/sources/{server_id}/webhook/{github|gitlab|generic}
```

不同提供方的验签头、投递 ID 头和支持的事件类型如下：

| Provider | 认证请求头 | Delivery ID 头 | 匹配的事件与项目字段 |
| --- | --- | --- | --- |
| `github` | `X-Hub-Signature-256`（`sha256=<HMAC-SHA256>`） | `X-GitHub-Delivery` | `X-GitHub-Event` 为 `push`，或 `action == "completed"` 的 `workflow_run`；项目取 `repository.full_name` |
| `gitlab` | `X-Gitlab-Token`（与密钥常量时间比对） | `X-Gitlab-Event-UUID` | `X-Gitlab-Event` 为 `Push Hook`，或 `object_attributes.status` 属于 `success\|failed\|canceled\|skipped` 的 `Pipeline Hook`；项目取 `project.path_with_namespace` |
| `generic` | `X-Gateway-Signature`（`sha256=<HMAC-SHA256>`） | `X-Gateway-Delivery` | JSON 请求体 `event` 为 `push\|ci_completed\|release\|deploy`；项目取 `project_id` |

通用事件请求体示例：

```json
{
  "event": "release",
  "project_id": "team/api",
  "ref": "main",
  "commit": "0123456789abcdef0123456789abcdef01234567"
}
```

Webhook 队列保证以下行为：

- 只有验签通过、`project` 匹配、分支 `ref` 匹配（自动对齐 `refs/heads/` 前缀）且携带合法 40/64 位 commit SHA 的事件才会入队；不匹配分支或非目标事件返回 `ignored: true`，不匹配项目返回 `403`。
- 重复的 `(server_id, provider, delivery_id)` 不会触发二次构建，直接返回已关联的 `run_id`。
- 服务正忙时到达的多条事件会合并，在当前任务结束后补跑一次。
- 事件里的 commit 只作为触发证据保存在 `trigger.commit`；真正构建时会重新 fetch 配置 `ref` 的最新 commit 并记录在 `provenance.commit`。只改动无关文件的提交不会改变文档哈希，因此不会重新生成工具。

## 3. 独立验收、变更审核与发布回退

### 负责人独立验收

服务负责人可以通过控制面为该服务保存一份独立的验收套件（`PUT /api/maintenance/sources/{id}/acceptance`），包含：

- `contracts`（最多 200 条）：验证工具输入 Schema、对本地 mock 服务的真实请求（方法、路径、查询参数、请求头、请求体）及脱敏后的输出结果，也支持 `expect_error: true` 覆盖错误路径。
- `routing`（1–200 条）：验证真实路由引擎在给定 `intent` 和 `context`下是否能命中 `expected`、避开 `forbidden` 或返回 `no_match`。

参考完整示例 [`examples/gitlab-acceptance.json`](../../examples/gitlab-acceptance.json)（配套 OpenAPI 文档见 [`examples/gitlab-openapi.yaml`](../../examples/gitlab-openapi.yaml)）。

独立验收的执行规则：

- 未保存验收套件时，任务报告 `acceptance.configured: false`，阶段为「未配置验收用例，等待负责人确认」。此时只有负责人手动发布才能生效，调度器的 `auto_publish` 不会发布；若构建完成后才保存了验收套件，发布会被 `409` 拒绝，需要重新检查。
- 已保存验收套件时，验收必须通过才能发布（无论手动还是自动）。

- 验收套件保存在独立的 `maintenance_acceptance` 表中，不会写入任务工作目录，也绝不发送给 Pi。
- 覆盖率门槛：每个候选工具至少有一条通过的非错误契约用例；每个已启用工具和本次新增工具至少被一条路由用例命中。缺少覆盖会在报告的 `missing_coverage` 中列出并阻止发布。
- 契约验收运行在网关内置的本地 mock HTTP/MCP 服务上，凭据统一替换为合成占位值 `acceptance-test`，真实上游凭据不会进入 mock。路由验收在候选注册表上运行，新增草稿工具在候选视图中临时视为启用，线上注册表保持不变。

### 审核触发条件与 `auto_publish`

验收通过后，网关把候选工具集与当前基线逐项比对，生成 `review` 报告。命中以下任意条件都会将 `review.required` 设为 `true`，强制等待负责人人工确认：

- `new_capability` 或 `removed`：新增或移除工具。
- `write_expansion` 或 `enablement`：只读工具变为写工具，或启用了原先禁用的工具。
- `input_breaking` 或 `output_changed`：输入 Schema 无法证明兼容（仅在 `additionalProperties: false` 且只新增可选属性等严格兼容扩展时免审），或输出 Schema 语义发生变化。
- `destination_changed`、`execution_changed` 或 `http_contract_changed`：工具名/HTTP 方法/路径变更、直连 HTTP 与适配器脚本互换，或 HTTP 参数编码与状态码响应契约变化。
- `adapter_code_changed`：`.mjs` 适配器文件的内容哈希发生变化。
- `generated_description_changed`：`format: "pi"` 时已有工具的描述发生变化。AI 写的描述要先给负责人读过；`openapi` 与 `native` 来源的描述直接取自上游，变化不触发审核。

只有同时满足「已配置验收套件且通过」、「`review.required == false`」且维护配置开启了 `auto_publish: true` 时，调度器才会自动发布兼容更新（例如修改上游工具描述/标签或增加兼容的可选参数）。

### 草稿禁用、原子发布与回退

- 权限边界由网关接管：无论模型在 `manifest.json` 中写了什么，网关都会覆盖 `enabled` 和 `revision`。已有工具保留原有的开关状态；**新增工具在草稿阶段一律保持禁用，只有在负责人确认发布后才启用**。
- 逐个工具决定：`POST /api/maintenance/runs/{id}/publish` 可携带可选请求体 `{"tools": {"<tool_id>": {"enabled": false, "description": "..."}}}`，覆盖候选工具的可见性与描述（描述去除首尾空白后不能为空，且不超过 4000 字节）。未列出的工具沿用默认值：新增工具启用，已有工具保留原开关。请求体只接受文档列出的字段，工具 ID 必须属于该任务的候选工具，否则返回 `400`。决定写入任务的 `tools`，回退以此为准。
- 原子发布：发布在同一 SQLite 事务中同时写入新注册表和任务状态，并切换运行时内存快照，使发现与调用读取同一份目录。
- 保持现状：对 `ready` 任务执行 `mgw maintenance dismiss <run_id>`（或 `POST /api/maintenance/runs/{id}/dismiss`）会保留当前工具并把任务标记为 `dismissed`，记录 `dismissed_by`/`dismissed_at`。被搁置的任务仍算作该服务最近一次检查过的版本：来源内容与工具基线都未变化时，后续检查以 `no_change` 结束，不会再次提醒；上游内容变化后会生成新的待确认任务。
- 防漂移校验：验收用例变化、维护配置变化、路由配置/模型/其他服务工具集合/执行模式/静态策略变化、目标服务工具基线已被人工修改，或 `revision/` 目录产物哈希与记录不符时，发布都会被 `409` 拒绝，必须重新执行检查。
- 原子回退：对已发布任务执行 `mgw maintenance rollback <run_id>`（或 `POST /api/maintenance/runs/{id}/rollback`）会恢复发布前的 `before` 工具快照；若该服务在发布后已被人工编辑或被更新的发布替代，回退会拒绝覆盖。任务记录保留 `published_by`/`published_at` 与 `rolled_back_by`/`rolled_back_at`。

## 4. Pi 与 Docker 沙箱配置

纯 `openapi` 和 `native` 同步不需要 Pi 或 Docker。使用 `format: "pi"` 或运行 `.mjs` 适配器前，需要安装 **Pi 1.4+**（已配置好模型或登录）与 Docker，并提前拉取默认 Node 沙箱镜像：

```sh
docker pull node@sha256:4b150b48b4116e2a22f2c39cc27025fbf4f153e2078fd3b14d159fdb5c7279da
```

相关环境变量：

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `GATEWAY_EXECUTION_MODE` | `docker` | `docker` 或 `local`。默认 `docker`，Docker 不可用时直接失败，不退回本机执行；`local` 仅用于可信本机调试 |
| `GATEWAY_SANDBOX_IMAGE` | `node@sha256:4b150b48...` | 自定义镜像，需包含 Node 22、`bash`、`timeout`，建议固定镜像 digest |
| `GATEWAY_PI_COMMAND` | `pi` | Pi 可执行文件绝对路径或命令名，默认从 `PATH` 查找 |
| `GATEWAY_PI_ENV` | 空 | 逗号分隔的额外环境变量名，透传给宿主 Pi 进程（用于自定义 provider 凭据），不会传给编码容器 |

网关默认已向宿主 Pi 透传 `PI_CODING_AGENT_DIR`、`PI_TELEMETRY`、`ANTHROPIC_API_KEY`、`OPENAI_API_KEY`、`GEMINI_API_KEY`、`GOOGLE_API_KEY`、`OPENROUTER_API_KEY` 和 `AZURE_OPENAI_API_KEY`。

### 沙箱隔离边界

- 宿主 Pi 会话以 `--mode rpc` 启动，显式关闭自动加载的扩展、skills、提示词模板、上下文文件、MCP 与内建文件/shell 工具（`--no-extensions --no-skills --no-prompt-templates --no-themes --no-context-files --no-mcp --no-approve --offline --no-builtin-tools`），只加载网关内嵌的受信任工具桥（`pi-sandbox.ts`）。
- 编码容器使用 `--network=none`、`--read-only`、`--cap-drop=ALL`、`--security-opt=no-new-privileges`、非 root 用户、64 进程上限、512 MB 内存、1 CPU、128 MB `/job` tmpfs 和 64 MB `/tmp` tmpfs。任务输入以只读方式挂载在 `/input`，独立验收用例、网关数据库、Git checkout、宿主 HOME 与 Docker socket 均不挂载。
- 编码完成后，网关通过大小受限的 JSON 导出 `/job/output` 下的顶层普通文件（最多 64 个文件、单文件不超过 1 MB、合计不超过 8 MB，拒绝子目录和符号链接），再固化到只读的 `revision/` 快照目录，并记录所有产物哈希。
- 编码容器带有 `sleep` 存活上限（任务超时再加 60 秒），宿主崩溃后容器也会自动退出。取消或超时时，网关通过 Unix 进程组或 Windows Job Object 终止进程树，并强制移除容器。Windows 下的 Docker Desktop 需要运行 Linux 容器，任务使用容器内的 `1000:1000` 用户。
- `verify.mjs` 在无网络、只读挂载 `revision/` 的短生命周期容器中运行（超时 60 秒），可连接同容器内的本地 mock 服务。
- 已发布 `.mjs` 适配器调用运行在独立的短生命周期容器中，只读挂载 `revision/`，启动前校验文件哈希，端点、参数和当前服务凭据通过 stdin 注入。宿主 loopback 地址通过 `--add-host=host.docker.internal:host-gateway` 映射为 `host.docker.internal`。**该容器具备出网能力，且目前没有按目标主机限制的出网代理**，务必为上游服务配置最小权限令牌。

### `.mjs` 适配器与产物契约

Pi 任务必须输出顶层普通文件：

- `manifest.json`：包含 `summary`（非空中文变更说明）和完整的 `tools` 替换数组（最多 200 个工具；未列出的旧工具会被移除）。
- `<name>.mjs`（需要代码适配时）：在工具定义中设置 `adapter` 字段指向文件名而非 `method`/`path`。只能使用 Node 内置模块，不允许外部 npm 包。多个工具可共用一个 `.mjs` 文件，按 `tool` 名称分发。
- `verify.mjs`（只要存在任意 `.mjs` 适配器就必须提供）：离线自测脚本，在本地起 mock HTTP 服务并用 `node:assert` 覆盖正常返回、上游错误、参数映射和 JSON 输出。后端会先运行 `node --check` 与 `node verify.mjs`，之后仍须通过独立验收才能发布。

适配器运行时的 stdin/stdout 协议：

- stdin 接收单个 JSON 对象：`{"tool": "<工具名>", "arguments": {...}, "endpoint": "<基地址>", "headers": {...}, "env": {...}}`。
- stdout 输出单个 JSON 结果（上限 8 MB），诊断日志写到 stderr，非零退出码视为调用失败。

## 5. 可选实时与沙箱验证命令

默认单测 `go test -race ./...` 覆盖签名 Webhook 去重/合并、配置漂移、发布竞争、取消、脱敏和回退路径。需要验证本机 Pi、真实 Docker 隔离或真实上游时，可按需运行以下受环境变量门控的集成测试：

```sh
# 1. 本机 Pi RPC 协议与本地模拟模型（不消耗云端模型额度）
GATEWAY_TEST_REAL_PI=1 go test -race ./internal/api -run TestPiRealRPCContract -v

# 2. 真实 Docker 文件/网络隔离、适配器执行与 Pi 沙箱（需先拉取默认沙箱镜像）
GATEWAY_TEST_DOCKER=1 GATEWAY_TEST_REAL_PI=1 go test -race ./internal/api ./internal/maintenance/sandbox -run 'TestDockerExecution|TestPiReal' -v

# 3. 真实 OpenAPI 后端连通导入测试（只读）
GATEWAY_TEST_BACKEND_URL=http://127.0.0.1:8080 go test ./internal/api -run TestLiveBackendOpenAPI -v

# 4. 真实 GitLab CI / 日志端到端维护、自动发布兼容变更与回退（全部为 GET 请求，使用临时数据目录）
GATEWAY_TEST_GITLAB_URL=https://git.example/api/v4 \
GATEWAY_TEST_GITLAB_PROJECT=team/api \
GATEWAY_TEST_GITLAB_TOKEN='你的只读令牌' \
  go test -race ./internal/api -run TestLiveGitLabMaintenanceChangeAndRollback -v
```

GitLab 端到端测试不会修改真实项目、流水线或本地网关数据，也不会在日志中打印令牌或作业日志正文。
