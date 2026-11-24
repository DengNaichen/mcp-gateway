# 控制面 HTTP API 契约

[`openapi.json`](openapi.json) 是网关自身 `/api` 的 OpenAPI 3.1 描述，桌面端和以后的网页控制台都按它与后端通信。

## 来源

文档由代码生成，不要手工编辑：

- 请求和响应结构体在 [`internal/apitypes`](../../internal/apitypes)，这个包不依赖任何其他 internal 包。
- 路由表 `apiRoutes` 在 [`internal/api/routes.go`](../../internal/api/routes.go)，记录每条路由的请求体、成功响应和查询参数；错误响应统一是 `Error`。
- 生成器在 [`internal/api/openapi_doc.go`](../../internal/api/openapi_doc.go)。字段没有 `omitempty` 时为必填；结构体不允许多余字段；切片、map 和指针可为 `null`。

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

## Reference Registry

管理员用 `GET /api/references` 列表、`PUT /api/references` 保存 Pack 元数据、`DELETE /api/references/{id}` 级联删除 Pack。用 `POST /api/references/{id}/import` 推送 `{"files":[{"path":"index.md","content":"# Index"}]}` 快照。请求体上限为 20 MiB，单篇上限为 1 MiB，每包须有 1 至 2,000 篇且正文总计最多 16 MiB。Pack 描述最多 1,024 个 Unicode 字符。命中密钥时返回路径、行号和规则。密钥扫描覆盖导入当时的凭据，导入之后配置的新凭据不触发已存快照重扫。相同 revision 的导入返回 `unchanged: true`。导入请求可附带与 PUT 请求同形的 `metadata`，在同一个事务中创建或更新 Pack 与快照。CLI 在首次导入或传入元数据选项时使用这一行为。

`POST /api/references/read` 与 MCP `read_reference` 使用相同的可见性规则。省略 `pack` 可列出可见 Pack 的 ID、名称、描述、文档数和 revision。省略 `path` 会打开 `index.md`、`README.md` 或生成的索引。可直接传入索引链接中的路径，读取支持百分号转义、前导 `./` 与 `#fragment`。分页从第 1 行开始，默认 400 行，单页正文最多 2,000 行和 64 KiB。有 `next_offset` 时用它继续读取。每页提供 `sha256`，可与前一页比较以确认其间的文档没有被替换。超出字节预算的单行会在 UTF-8 字符边界截断，下一页从后续一行开始。

共享模式下，主体的 `references` 白名单接受 Pack ID 或 `"*"`。未配置与空列表均拒绝全部 Pack，包括管理员。工具的 `tools` 白名单为空时仍沿用工具现有准入规则。示例给 `ci-reader` 授权 `project-docs`，并让管理主体仅管理 Pack。Pack 的 `repos` 必填，接受单独的 `"*"` 或已绑定的网关仓库 ID。仓库授权依附于 ID，重新绑定同一个 ID 会保留关联。[`examples/access.json`](../../examples/access.json)

REST 读取支持 `X-Gateway-Scope` 和管理员显式 `sim_scope`。启用仓库隔离且缺少作用域时返回 `403 scope_required`。缺失、停用和未授权资源统一返回 `404 reference_not_found`。单独调用参考资料读取时使用 Reference Registry 的白名单和作用域，`policy_rules` 作用于工具调用。

`GET /api/events/query?protocol=reference` 可查询读操作的允许和拒绝审计。详情记录 Pack、路径、哈希、revision、分页与作用域，无 Markdown 正文。拒绝规则仅向管理员展示。

```sh
gatewayctl ref import project-docs ./docs -repos '<repository-id>'
gatewayctl ref list
gatewayctl ref read project-docs
gatewayctl ref read project-docs topic/guide.md -offset 401 -limit 100 -raw
gatewayctl ref delete project-docs
```

在共享模式下使用 `GATEWAY_TOKEN` 认证。配置了本机管理令牌的实例也支持 `GATEWAY_ADMIN_TOKEN`。读命令默认从当前工作目录签发仓库作用域。
