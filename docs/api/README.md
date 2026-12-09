# 控制面 HTTP API 契约

[`openapi.json`](openapi.json) 是网关 `/api` 控制面的 OpenAPI 3.1 描述，桌面端、`mgw` CLI/TUI 与评测工具均按此契约与后端通信。

相关文档：[系统架构总览](../design/architecture.md)、[安全模型与信任边界](../design/security-model.md)、[上游接入指南](../guides/upstreams.md)、[仓库作用域、策略与凭据护栏](../guides/scopes-and-guardrails.md)。

## 来源与生成

`openapi.json` 由代码生成，不要手工编辑：

- 请求与响应结构体位于 [`internal/apitypes`](../../internal/apitypes)，该包不依赖任何其他 `internal/*` 包。
- 路由表 `apiRoutes` 位于 [`internal/api/routes.go`](../../internal/api/routes.go)，登记每条路由的请求体、成功响应和查询参数；错误响应统一为 `Error`。
- 生成器位于 [`internal/api/openapi_doc.go`](../../internal/api/openapi_doc.go)。字段不带 `omitempty` 时为必填；结构体不允许多余字段；切片、map 和指针可为 `null`。服务端在 `PATCH` 路由上严格拒绝未知字段，其余路由忽略未知字段。

修改 `apitypes` 字段或路由表后重新生成：

```sh
go test ./internal/api -run TestOpenAPIDocumentIsCurrent -update
```

## 契约测试

[`internal/api/contract_test.go`](../../internal/api/contract_test.go) 在以下情况失败：

| 测试 | 失败条件 |
| --- | --- |
| `TestOpenAPIDocumentIsCurrent` | 修改了 `apitypes` 字段或路由表，但未重新生成 `openapi.json` |
| `TestRouteTableMatchesMux` | 注册了 `/api` 路由但未写入 `apiRoutes`，或反之 |
| `TestHandlersUseDocumentedTypes` | handler 解码或响应的类型与 `apiRoutes` 不一致，或直接响应未声明的 `map` |
| `TestResponsesMatchSchema` | 真实后端响应不符合 OpenAPI Schema |

[`internal/api/wire_test.go`](../../internal/api/wire_test.go) 保证领域类型新增字段时，`apitypes` 同步更新。

[`internal/apiclient`](../../internal/apiclient) 中的 `TestClientCoversEveryDocumentedRoute` 读取 `openapi.json`，在路由缺少客户端方法或客户端请求未登记路径时失败。有意不封装的路由登记在 `clientExclusions` 中。

## 线缆语义与路由约束

管理客户端可以直接读取细分资源，无需加载 `GET /api/bootstrap`：

| 路由 | 说明 |
| --- | --- |
| `GET /api/setup/status` | 引导进度、最近连接检查与各服务的就绪判定 |
| `GET /api/servers`、`GET /api/servers/{id}` | 服务定义 |
| `GET /api/servers/{id}/tools`、`GET /api/tools?server_id=&enabled=` | 工具管理视图，包含已停用的工具 |
| `GET /api/settings`、`GET /api/model-profiles` | 当前模型设置与已保存的模型档案 |
| `GET /api/approvals/{id}`、`GET /api/events/{id}` | 单条审批单与单条审计事件 |
| `PATCH /api/servers/{id}`、`PATCH /api/tools/{id}` | 局部更新请求体中出现的字段 |
| `DELETE /api/tools/{id}` | 删除单个工具 |
| `POST /api/cli/exec` | 按固定能力白名单执行受控 CLI 服务子命令 |
| `GET /api/skills`、`PUT /api/skills`、`DELETE /api/skills/{id}` | 管理声明式 Skill 准入白名单 |

### Overview 请求统计

`bootstrap.pulse` 从旧到新返回 48 个 15 分钟槽，含当前槽。每槽按记录时间划入左闭右开的区间。请求包括发现、调用、结构查询和客户端握手；配置和审批决定保留在审计日志中。成功、错误、未命中和待审批分别计数。宿主和服务两组各自覆盖槽内的全部请求，服务键为空表示当时未记录归属。

`writes` 仅计入记录为可写且已派发的调用。历史记录缺少读写属性时归入 `unknown_access`，不按当前目录补录。上下文节省使用同一批已命中且记录了候选数及返回列表的发现请求。工具命中次数累计，名称、服务和读写属性取该槽最近一次选择的记录。

日志下钻将宿主键原样传给 `/api/events/query` 的 `request_host`，以 `since`（含）和 `until`（不含）限定同一窗口。翻页使用独立的 `before` 游标。审批列表按状态翻页时，以末条记录的 ID 作为下一页的 `before_id`；bootstrap 中的 `pending_approvals` 是完整队列总数。

### 服务就绪

`GET /api/setup/status` 的 `source_readiness` 以服务 ID 为键，`GET /api/bootstrap` 在 `setup` 中返回相同结构。每条结果包含服务状态、建议动作、工具总数与开放数。凭据元数据包含引用名称、配置状态和当前生效的 OAuth 状态，也可能包含可切换的 OAuth 目标。缺失的变量名出现在 `missing_vars`。仍然有效的调用失败出现在 `invoke_failure`，包含工具 ID、时间和脱敏描述。连接检查的时间、详情和历史标记仍由同一响应中的 `source_checks` 提供。

- `status` 取值为 `demo`、`disabled`、`missing_credentials`、`oauth_required`、`connection_failed`、`invoke_failed`、`unverified`、`no_open_tools` 或 `ready`。
- `action` 取值为 `none`、`fill_credentials`、`oauth_sign_in`、`test_connection`、`open_read_only_tools` 或 `open_tools`。
- `POST /api/servers/{id}/sync` 使用已保存的 MCP 定义同步工具。成功和失败的连接检查均保存到后端，供两端读取。

关键线缆规则：

- **列表形态与缓存**。新增的列表接口统一返回 `{"items": [...]}`，已有列表接口保持原结构。服务、工具、模型设置与模型档案读取接口均返回 `Cache-Control: no-store`。
- **`PATCH` 语义**。请求体必须为 JSON 对象，字段名区分大小写，未知字段返回 `400`。省略或为 `null` 的字段保持原值，出现的字段整体替换，空 map 或空数组表示清空。`PATCH /api/servers/{id}` 省略 `headers` 和 `env` 时保留它们引用的已保存凭据，仅在替换后不再引用时才清理。`PUT /api/servers`、`PATCH /api/servers/{id}` 与 `POST /api/servers/openapi` 改变上游目标（目标字段见[上游接入指南](../guides/upstreams.md#修改上游目标会清除已保存凭据)）时清除未随请求提供的已保存凭据与 OAuth 会话，响应以 `cleared_credentials`（仅键名）和 `oauth_cleared` 报告。`PATCH /api/servers/{id}` 的 `credentials` 为只写字段，与配置原子保存，永不回显。
- **模型档案保存**。`PUT /api/model-profiles` 传入 `id` 时按该 ID 更新或新建；省略 `id` 时更新地址和模型相同的已有档案。
- **审批与执行响应**。`POST /api/invoke` 与 `POST /api/cli/exec` 在命中审批策略且未携带有效已批准 `approval_id` 时返回 `202` 与审批挑战载荷，正常执行返回 `200`。
- **受控 CLI 与 Skill 线缆约束**。`kind: "cli"` 服务的 8 个内置工具仅允许通过 `PATCH` 修改 `enabled`，尝试其他修改或删除返回 `400 cli_tool_protected`。保存或运行受控 CLI 时若可执行文件漂移或哈希不符，返回 `409 cli_binary_changed`；命令或参数不在白名单内返回 `400 cli_command_denied`。`PUT /api/skills` 的 `allowed_repos` 与 `allowed_services` 仅接受合法 ID 列表或单个通配符 `["*"]`；携带 `skill_id` 的调用在审计详情中记录 `skill_trust: "declared"`。操作步骤见 [上游接入指南](../guides/upstreams.md) 与 [仓库作用域、策略与凭据护栏](../guides/scopes-and-guardrails.md)。
- **404 与错误码约定**。ID 不存在时：`/api/servers/{id}` 及其子路由返回 `404 server_not_found`，`PATCH`/`DELETE /api/tools/{id}` 返回 `404 tool_not_found`，`GET /api/approvals/{id}` 返回 `404 approval_not_found`，`GET /api/events/{id}` 返回 `404 event_not_found`。对不存在的审批单执行 `approve` 或 `deny` 返回 `403 approval_invalid`；`POST /api/invoke` 调用不存在的工具返回不带 `code` 的 `404`。
- **审计事件跟随游标**。`GET /api/events/query` 携带 `after` 时按事件提交顺序返回，并始终附带 `next_cursor`。持续跟随时把上一页的 `next_cursor` 原样传给下一次的 `after`，此后提交的每条事件恰好返回一次（含记录时间较早但提交较晚的事件）。`after` 也接受 RFC3339Nano 时间戳或 `时间|事件ID` 游标作为起点。跟随返回的 `next_cursor` 是提交序号（`seq:<n>`），不是时间戳，不能用作 `before`。
- **引导配置部分成功码**。`POST /api/setup/source` 在服务已保存但连通性检查未通过时返回 `code: "source_saved_unverified"`；`POST /api/setup/model` 在配置已保存但路由测试未通过时返回 `model_saved_unverified`。配置未保存时返回底层错误自带的错误码，无错误码时统一返回 `model_not_saved`。
