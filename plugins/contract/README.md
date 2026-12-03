# 插件契约快照

本目录记录 App 与客户端插件之间的契约，按插件 API 级别分目录保存：`level-<N>/` 是 `pluginApi.level` 为 N 时 App 提供的契约。各级别目录合在一起就是 App 与插件的兼容矩阵：App 支持 [profiles.json](../../internal/buildinfo/profiles.json) 中 `pluginApi` 的 `[minLevel, level]` 区间，插件 Release 清单的 `api_level` 落在该区间内才会提供给这个 App（判定逻辑见 [客户端与 CLI 接入](../../docs/guides/clients-and-cli.md)）。

| 文件 | 契约面 | 生成测试 |
| --- | --- | --- |
| `mcp-tools.json` | `discover_tools` / `invoke_tool` 的输入 schema、注解与结果结构 | [internal/api](../../internal/api/plugin_contract_test.go) |
| `http.json` | Hook 与 `gatewayctl` 代理命令访问的 `/api` 操作及其 schema，取自 [openapi.json](../../docs/api/openapi.json) | [internal/api](../../internal/api/plugin_contract_test.go) |
| `scope-token.json` | Hook 签发、App 校验的 scope token：格式、参数哈希、保留上下文字段、Agent 列表与签名测试向量 | [internal/api](../../internal/api/plugin_contract_test.go) |
| `gatewayctl.json` | 插件 skills 可用的 `gatewayctl` 全局参数、命令及其发出的请求 | [cmd/gatewayctl](../../cmd/gatewayctl/plugin_contract_test.go) |
| `release.json` | 插件 Release 清单格式、必需客户端与模板占位符的渲染规则 | [internal/clientplugin](../../internal/clientplugin/plugin_contract_test.go) |

快照不含描述文案；改写描述不影响兼容性，不会触发测试失败。`TestPluginDocsUseContractCommands` 另外检查插件 Markdown 中的每条 `gatewayctl` 命令只使用上述命令与全局参数。

## 契约变化时

`go test ./...` 会将上述契约面与当前级别的快照比较，不一致即失败。比较工具见 [internal/pluginapitest](../../internal/pluginapitest/pluginapitest.go)。处理方式：

1. 在同一改动中将 `pluginApi.level` 加 1。插件从 `main` 构建，新插件可能依赖这次改动，升级后新插件只会提供给新 App。
2. 如果 App 不再兼容旧插件（删除或重命名字段、工具、参数或接口），同时提高 `pluginApi.minLevel`。
3. 运行 `PLUGIN_CONTRACT_UPDATE=1 go test ./... -run PluginContract` 记录新级别的快照。该命令只写入缺失的快照，不覆盖已有文件。

已记录级别的快照是兼容历史，保持不变。只有当该级别尚未随任何 `plugin-v*` Release 发布，或改动确实不影响任何插件时，才删除对应文件后重新记录。
