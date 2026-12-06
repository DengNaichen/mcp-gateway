# AGENTS.md

## Git & Worktree

- Git 分支、worktree、提交、PR、合并后回收与编译产物清理遵循 [.agents/skills/git-workflow/SKILL.md](.agents/skills/git-workflow/SKILL.md)。
- 主 checkout（`~/Developer/mcp-gateway`）保持在干净的 `main`；新开工作通过 [.agents/skills/git-workflow/scripts/new-worktree](.agents/skills/git-workflow/scripts/new-worktree) 创建在 `<主 checkout>/.worktrees/<branch-slug>`（已由 `.gitignore` 忽略），不在 `~/Developer/` 下平铺创建 worktree 目录。
- PR 合并后从干净的主 checkout 运行 [.agents/skills/git-workflow/scripts/finish-branch](.agents/skills/git-workflow/scripts/finish-branch) 完成 worktree 与分支回收。

### Git 提交署名

当提交包含 agent 编写的改动时，遵循现有提交格式，在提交消息末尾空一行，再按实际参与编写的工具添加署名。每条署名单独一行，只出现一次。

- Codex：`Co-work with Codex`
- Antigravity：`Co-work with Antigravity`

如果两者都参与编写，且各自的改动都包含在同一个提交中，保留两行署名。

## Lint 与分层

- `internal/*` 的分层依赖由 depguard（[.golangci.yml](.golangci.yml)）与 [scripts/check-foundation.py](scripts/check-foundation.py)（传递依赖与其他属性）共同强制；提交前运行 `golangci-lint run`（格式化用 `golangci-lint fmt`）。
- [scripts/check-mcp-boundaries.go](scripts/check-mcp-boundaries.go) 检查面向 Agent 的 MCP 输入与输出边界。

## 架构与契约

- 控制面 `/api/*` REST 契约以 [docs/api/openapi.json](docs/api/openapi.json) 为准（说明见 [docs/api/README.md](docs/api/README.md)）；桌面端（`cmd/gateway-desktop`）与终端视图（`cmd/mgw/tui`）仅通过 `/api/*` 与后端通信。
- 包分层、17 张 SQLite 表、并发锁序与 Dev / Stable 渠道隔离以 [docs/design/architecture.md](docs/design/architecture.md) 为准；双 MCP 元工具输入输出边界与追踪字段见 [docs/design/call-flow-and-tracing.md](docs/design/call-flow-and-tracing.md)；安全边界与凭据脱敏不变量见 [docs/design/security-model.md](docs/design/security-model.md)。

## Docs

- 仓库文档分层、索引与单一事实来源规则见 [docs/README.md](docs/README.md)；只记录当前代码库已实现的事实，不在 `docs/` 中维护待办清单。
- 所有 Markdown 本地链接必须使用仓库相对路径，提交前运行 `python3 scripts/check-doc-links.py`。

## Prototypes

- UI / 交互原型设计、本地预览与校验流程遵循 [.agents/skills/prototype/SKILL.md](.agents/skills/prototype/SKILL.md)。
- 原型是 `prototypes/` 下一个长期维护的 Svelte 应用（约定见 [prototypes/README.md](prototypes/README.md)）：`src/pages/` 逐页复刻当前桌面端，`src/explore/` 放方案对比；颜色、API 类型与文案从 `internal/sailpalette`、[docs/api/openapi.json](docs/api/openapi.json) 与 Go i18n 目录派生，mock 数据集中在 `src/lib/mock/`，不在单个原型里另造。
- 在开发新界面、调整布局层级、精简文案或修改交互流程前，先在 `src/explore/` 做对比，并查阅 [prototypes/design/](prototypes/design/control_plane_design.md) 中已定稿的信息层级与降噪规则；桌面端界面改动合入后同步更新 `src/pages/`。
- 提交前运行 `python3 .agents/skills/prototype/scripts/verify-prototype.py`（生成文件新鲜度、`svelte-check`、构建与文档链接）。
- 原生桌面端代码实现遵循 `cmd/gateway-desktop/`（`mygo/ui`）架构与 `cmd/gateway-desktop/internal/theme/theme.go` 中的 Stripe Sail / Linear 极简主题与描述清洗规范；本地 Dev 运行、打包与桌面验收遵循 [.agents/skills/desktop-dev/SKILL.md](.agents/skills/desktop-dev/SKILL.md)。

## Release

- 应用发版、独立插件发版（`plugin-vX.Y.Z`）、GitHub Releases 流水线与本地 macOS 签名公证遵循 [.agents/skills/release/SKILL.md](.agents/skills/release/SKILL.md)。
- 版本号升级与打标统一通过 [.agents/skills/release/scripts/bump-version.sh](.agents/skills/release/scripts/bump-version.sh) 更新 [internal/buildinfo/profiles.json](internal/buildinfo/profiles.json) 并推送 `v<version>` tag，由 [.github/workflows/release.yml](.github/workflows/release.yml) 完成双端验证后发布。
- 本地签名公证与打包调试使用 [.agents/skills/release/scripts/release-macos-local.sh](.agents/skills/release/scripts/release-macos-local.sh)。

## Routing Eval（实验性）

- 工具路由评测与上下文 token 测量流程见 [.agents/skills/routing-eval/SKILL.md](.agents/skills/routing-eval/SKILL.md)（该闭环目前尚未完全跑通，依赖本机运行的网关、真实模型凭据与特定上游服务集合，**谨慎使用**，不作为默认或 CI 门禁）。
