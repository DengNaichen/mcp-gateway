# 控制面 HTTP API 契约

[`openapi.json`](openapi.json) 是网关自身 `/api` 的 OpenAPI 3.1 描述，桌面端和以后的网页控制台都按它与后端通信。

## 来源

文档由代码生成，不要手工编辑：

- 请求和响应结构体在 [`internal/apitypes`](../../internal/apitypes)，这个包不依赖任何其他 internal 包。
- 路由表 `apiRoutes` 在 [`internal/api/routes.go`](../../internal/api/routes.go)，记录每条路由的请求体、成功响应和查询参数；错误响应统一是 `Error`。
- 生成器在 [`internal/api/openapi_doc.go`](../../internal/api/openapi_doc.go)。字段没有 `omitempty` 时为必填；结构体不允许多余字段；切片、map 和指针可为 `null`。服务端只在 `PATCH` 路由上拒绝多余字段，其余路由会忽略它们。

修改 apitypes 字段或路由后重新生成：

```sh
go test ./internal/api -run TestOpenAPIDocumentIsCurrent -update
```

## 契约测试

`internal/api/contract_test.go` 在以下情况下失败：

| 测试 | 失败条件 |
| --- | --- |
| `TestOpenAPIDocumentIsCurrent` | 修改了 apitypes 字段或路由表，但没有重新生成 `openapi.json` |
| `TestRouteTableMatchesMux` | 注册了 `/api` 路由但没写进 `apiRoutes`，或反过来 |
| `TestHandlersUseDocumentedTypes` | handler 解码或响应的类型与 `apiRoutes` 不一致，或直接响应 `map` 等未声明的类型 |
| `TestResponsesMatchSchema` | 真实后端的响应不符合文档中的 schema |

`internal/api/wire_test.go` 另外保证领域类型新增字段时，apitypes 同步更新。

[`internal/apiclient`](../../internal/apiclient) 的 `TestClientCoversEveryDocumentedRoute` 读取 `openapi.json`，在路由缺少对应的客户端方法，或客户端方法请求了未登记的路径时失败。有意不封装的路由登记在该测试的 `clientExclusions` 中。

## 管理读取与局部更新

管理客户端不需要加载 `GET /api/bootstrap`：

| 路由 | 说明 |
| --- | --- |
| `GET /api/servers`、`GET /api/servers/{id}` | 服务定义 |
| `GET /api/servers/{id}/tools`、`GET /api/tools?server_id=&enabled=` | 工具的管理视图，包含已停用的工具 |
| `GET /api/settings`、`GET /api/model-profiles` | 当前模型设置和已保存的模型配置 |
| `GET /api/approvals/{id}`、`GET /api/events/{id}` | 单条审批单和单条审计事件 |
| `PATCH /api/servers/{id}`、`PATCH /api/tools/{id}` | 只修改请求体中出现的字段 |
| `DELETE /api/tools/{id}` | 删除单个工具 |

- 新增的列表响应统一为 `{"items": [...]}`。已有的列表路由保持原有形状。
- `PATCH` 请求体必须是一个 JSON 对象，字段名区分大小写，未知字段返回 `400`。省略或为 `null` 的字段保持原值，出现的字段整体替换，空 map 或空数组表示清空。`PATCH /api/servers/{id}` 省略 `headers` 和 `env` 时保留它们引用的已保存凭据，只有替换后不再被引用的凭据才会删除。
- 服务、工具、模型设置和模型配置的读取接口返回 `Cache-Control: no-store`。
- `PUT /api/model-profiles` 带 `id` 时只保存该 ID 的配置，ID 不存在则新建。不带 `id` 时更新地址和模型相同的配置。
- 受控 CLI 服务的工具只能通过 `PATCH` 修改 `enabled`，不能单独删除，否则返回 `400 cli_tool_protected`。
- 以下管理接口在 ID 不存在时返回 `404` 和对应的 `code`：`/api/servers/{id}` 及其子路由返回 `server_not_found`，`PATCH` 和 `DELETE /api/tools/{id}` 返回 `tool_not_found`，`GET /api/approvals/{id}` 返回 `approval_not_found`，`GET /api/events/{id}` 返回 `event_not_found`。其他接口沿用各自的约定：对不存在的审批单执行 `approve` 或 `deny` 返回 `403 approval_invalid`，`POST /api/invoke` 调用不存在的工具返回不带 `code` 的 `404`。
- `GET /api/events/query` 带 `after` 时按事件提交的先后顺序返回，并且总是返回 `next_cursor`。持续跟随时把上一页的 `next_cursor` 原样作为下一次的 `after`，此后提交的每个事件恰好返回一次，包括记录时间较早但提交较晚的事件。`after` 也接受 RFC3339Nano 时间戳或 `时间|事件ID` 游标作为起点，从第一条时间更晚的事件开始跟随。跟随返回的 `next_cursor` 是提交位置（`seq:<n>`），不是时间，不能用作 `before`。
- `POST /api/setup/source` 在服务已保存但连接未通时返回 `code: "source_saved_unverified"`。`POST /api/setup/model` 在设置已保存但路由未通时返回 `model_saved_unverified`。设置未保存时（参数无效、连接测试失败或保存失败）返回该错误自带的错误码，没有错误码时返回 `model_not_saved`。

## 受控 GitHub CLI 与 Skill 准入

管理员通过 `PUT /api/servers` 注册 `kind: "cli"` 的服务。`gatewayctl` 默认使用服务 ID `gh`。配置需提供本机 `gh` 命令和 `env: {"GH_TOKEN":"${GH_TOKEN}"}`。网关解析并保存绝对路径与 `command_sha256`，通过 `PUT /api/servers/{id}/credentials` 保存 GitHub 凭据。首次注册时生成 8 个停用的工具，通过 `POST /api/servers/{id}/tools` 启用。更新二进制时，在保存配置时显式提交新文件的 SHA-256。执行前的检查失败时返回 `cli_binary_changed`。

- 读取工具为 `pr.list`、`pr.view`、`issue.list`、`issue.view` 和 `repo.view`，返回固定的 JSON 字段。
- 写入工具为 `issue.comment`、`pr.comment` 和 `pr.merge`。可以用现有审批规则要求人工审批，并通过 `approval_id` 以相同的参数、Skill 和作用域重试。
- `POST /api/cli/exec` 接收 `service_id` 和从子命令起始的 `argv`。所有操作都需要显式指定 GitHub `OWNER/REPO`。列表支持 `--state` 和 `--limit`，评论支持 `--body`，合并需要从 `--squash`、`--merge` 和 `--rebase` 中选择一种。

```sh
gatewayctl exec -- pr view 42 -R owner/repo
gatewayctl exec -skill release -- pr merge 42 -R owner/repo --squash
```

`gatewayctl exec` 默认用本地 `scope.key` 签署请求，缺少密钥时会报告具体错误。`-scope off` 显式发送未签名请求，仍受网关的作用域策略约束。收到审批挑战时，命令输出 JSON 和重试提示，退出码为 75。

管理员通过 `GET /api/skills`、`PUT /api/skills` 和 `DELETE /api/skills/{id}` 管理 Skill 准入。`allowed_repos` 使用网关仓库 ID，`allowed_services` 使用服务 ID，每个列表也可用单独的 `"*"`。REST、MCP 和 CLI 调用可以提交 `skill_id`。网关检查已声明的 Skill，并在审计中标记 `skill_trust: "declared"`。签名证明的是请求完整性和仓库作用域。省略 `skill_id` 时沿用普通调用策略。CLI 审计支持按 `protocol=cli`、`repo_id`、`service_id`、`action` 和 `skill_id` 查询。
