# MCP Gateway

[English](README.md) | 简体中文

一个面向本机 Coding Agent 的 MCP 网关。后端使用 Go 与 SQLite，桌面控制台使用 MyGo 原生界面，远程或无界面环境提供 `mgw tui`。网关默认在进程内通过 BM25F 从已授权工具中检索候选（也可按需开启 Decisions 路由），对客户端固定暴露 `discover_tools` 与 `invoke_tool` 两个 MCP 元工具，并结合 `gateway-hook` 仓库作用域、静态策略、人工审批、受控 CLI 执行、6 大主流客户端插件、OpenAPI 原生映射、浏览器 OAuth 2.0 与 Pi 自动维护控制工具访问。

## 安装正式版

Windows 用户从 [GitHub Releases](https://github.com/DengNaichen/mcp-gateway/releases) 下载对应架构的 `mcp-gateway-setup-…-amd64.exe` 或 `mcp-gateway-setup-…-arm64.exe`。安装器按当前用户安装桌面端，并把 `mgw` 加入用户 PATH。打开新的 PowerShell 或 Windows Terminal 会话后即可使用 `mgw`。

在 macOS 或 Linux 上使用日常登录账户运行，重复执行即可原地升级。安装脚本会拒绝 `root` 用户。

```sh
curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh
```

- **macOS**：安装并启动 `MCP Gateway.app`，同时在 `~/.local/bin` 添加 `mgw`。
- **Linux**：安装无界面服务端、Hook 与 CLI（`mgw`）。追加 `--service` 可注册 systemd 用户服务，默认监听 `127.0.0.1:8788`，采用本机回环护栏模式：

```sh
curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh -s -- --service
```

双平台均可用 `--uninstall` 卸载，数据库与配置默认保留：

```sh
curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh -s -- --uninstall
```

## 从源码启动

从源码构建后端需要 Go 1.27.4 或更高版本；打包桌面端与运行 `scripts/*.mjs` 需要 Node.js 22.12+。网络受限时可设置 `GOPROXY=https://goproxy.cn,direct`。

```sh
make setup          # 下载 Go 依赖
make dev            # 启动 Dev 原生桌面端（内嵌网关，默认 127.0.0.1:8789）
./start.sh          # 启动无界面 Dev 网关（可用 -addr 改端口）
make build          # 构建 bin/dev/{gateway,mgw-dev,gateway-sshlogs,gateway-hook}
go test ./...       # 运行单元测试
```

本地源码与日常打包默认走 Dev 渠道（`127.0.0.1:8789`），正式发布走 Stable 渠道（`127.0.0.1:8788`）。两者应用标识、数据目录与客户端配置键完全隔离，可同时安装运行，详见 [系统架构](docs/design/architecture.md)。

### 嵌入 Go 应用或独立运行数据面

SDK 需要 Go 1.27.4 或更高版本，版本号跟随仓库根模块。将 `GATEWAY_REV` 设为要集成的发布标签或提交，再运行：

```sh
go get "github.com/DengNaichen/mcp-gateway/core@${GATEWAY_REV}"
```

宿主向 `core.New` 提供已验证身份、不可变快照、按服务解析的凭据、同步审计函数和宿主管理的追踪记录器。需要人工审批的工具还需共享审批后端。在认证中间件后挂载 `mcpserver.Handler` 即可提供网关工具。已有 MCP 服务可调用 `mcpserver.RegisterTools` 注册工具，再用 `mcpserver.HTTPHandler` 让工具、资源和提示词共用一个端点。[可运行示例](core/mcpserver/example_test.go) · [HTTP 与跨实例审批测试](core/mcpserver/runtime_test.go)

静态目录可通过 `go run ./cmd/gateway-core -listen 127.0.0.1:8080 < snapshot.json` 启动。设置 `GATEWAY_CORE_TOKEN` 用于 Bearer 认证。配置示例与信任边界见[系统架构](docs/design/architecture.md)。

## 接入本地 Agent

网关的 MCP Streamable HTTP 入口为 `http://127.0.0.1:8789/mcp`（Stable 正式版为 `8788`），管理 API 位于 `/api/*`，根路径 `/` 仅返回指向 `/mcp` 与 `/api/health` 的 404 JSON。

```json
{
  "mcpServers": {
    "mcp-gateway-dev": {
      "type": "http",
      "url": "http://127.0.0.1:8789/mcp"
    }
  }
}
```

网关固定暴露两个 MCP 元工具，不依赖客户端动态注入工具列表：

- `discover_tools({intent, context?, services?})`：在当前身份与仓库授权范围内检索最相关的工具定义（含完整 `input_schema`）。
- `invoke_tool({tool_id, arguments, approval_id?})`：二次校验开关、权限、策略与 JSON Schema 后执行上游调用。

推荐使用桌面端「连接客户端」或 `mgw plugin` 为 Codex CLI、Claude Code、Cursor、OpenCode v2、Pi 与 Antigravity 一键安装官方插件（同时配置 MCP 入口与 `gateway-hook` 仓库签名）：

```sh
mgw plugin install -client claude
mgw plugin status
```

客户端配置细节、CLI 子命令、`mgw tui` 与 Decisions 模型档案见 [客户端与 CLI 使用指南](docs/guides/clients-and-cli.md)。

## 控制台概览

MyGo 原生桌面端（`cmd/gateway-desktop`）侧栏包含 8 个顶层页面：

**工作台**

1. **概览**：接入向导、近 12 小时运行脉冲与最近 MCP 请求状态。
2. **服务**：管理 MCP stdio / Streamable HTTP（含浏览器 OAuth）、HTTP / OpenAPI 与受控 CLI 上游，内置「MCP 市场」标签、Keychain 凭据配置、Skill 准入列表与自动维护入口。
3. **工具目录**：按服务与读写属性浏览当前已启用工具的摘要与 Schema。
4. **仓库绑定**：维护仓库锚点、仓库授权矩阵、静态策略规则（`deny` / `approve`）与 `enforce` 隔离开关。
5. **连接客户端**：安装、更新、卸载 6 大客户端官方插件及用户级 MCP 配置，并查看 `mgw` CLI 状态。

**观测与调试**

6. **调用追踪**：按 Agent 回合展示找工具、查 Schema 与上游调用的瀑布图，支持 OTLP 导出。
7. **审计日志**：置顶待审批请求，按协议、决策、仓库与服务筛选请求记录。
8. **路由沙盒**：输入自然语言意图（可选模拟仓库作用域）测试路由结果并试调用工具。

无界面或 SSH 场景可运行 `mgw tui`，在终端内操作概览（Overview）、服务（Services）、工具（Tools）、作用域（Scopes）、调用追踪（Traces）、审计（Audit）与模型（Models）7 个视图。

## 文档导航

完整索引（含 UI 原型与路由评测）及文档分层规则见 [docs/README.md](docs/README.md)。

### 使用指南（`docs/guides/`）

- [客户端、CLI 与 TUI](docs/guides/clients-and-cli.md)：6 大客户端插件、MCP 接入、`mgw`、TUI 与 Decisions 模型档案。
- [上游服务接入](docs/guides/upstreams.md)：MCP stdio / OAuth、OpenAPI 原生映射、受控 `gh` CLI、`gateway-sshlogs` 与 MCP 市场。
- [仓库作用域与护栏](docs/guides/scopes-and-guardrails.md)：仓库绑定、`gateway-hook`、静态策略、审批队列、Skill 准入与 Keychain 凭据脱敏。
- [持续维护与 Pi 沙箱](docs/guides/maintenance.md)：OpenAPI / MCP 确定性同步、Webhook、Pi + Docker 编码沙箱、独立验收与回退。

### 设计与契约（`docs/design/`、`docs/api/`）

- [系统架构](docs/design/architecture.md)：三层平面、包依赖 DAG、并发锁序、17 张 SQLite 表与 Dev / Stable 渠道隔离。
- [调用链与追踪边界](docs/design/call-flow-and-tracing.md)：端到端时序、双 MCP 元工具输入输出边界与 OTel / tooltrace span。
- [路由策略](docs/design/routing.md)：本地 BM25F 默认发现与 Decisions 三步路由策略。
- [安全模型](docs/design/security-model.md)：本机回环、`scope.key`、策略 / Skill / 受控 CLI 信任边界与脱敏不变量。
- [控制面 HTTP API](docs/api/README.md)：REST 接口说明与受契约测试守护的 [OpenAPI 3.1 规范](docs/api/openapi.json)。
