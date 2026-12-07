# AGENTS.md

## Git & Worktree

- Git 分支、worktree、提交、PR、合并后回收与编译产物清理遵循 [.agents/skills/git-workflow/SKILL.md](.agents/skills/git-workflow/SKILL.md)。
- 主 checkout（`~/Developer/mcp-gateway`）保持在干净的 `main`；新开工作通过 [.agents/skills/git-workflow/scripts/new-worktree](.agents/skills/git-workflow/scripts/new-worktree) 创建在 `<主 checkout>/.worktrees/<branch-slug>`（已由 `.gitignore` 忽略），不在 `~/Developer/` 下平铺创建 worktree 目录。
- PR 合并后从干净的主 checkout 运行 [.agents/skills/git-workflow/scripts/finish-branch](.agents/skills/git-workflow/scripts/finish-branch) 完成 worktree 与分支回收。

### Git 提交署名

当提交包含 agent 编写的改动时，遵循现有提交格式，在提交消息末尾空一行，再按实际参与编写的工具添加标准 Git `Co-authored-by` trailer。每条署名单独一行，只出现一次。

- Codex：`Co-authored-by: Codex <noreply@openai.com>`
- Antigravity：`Co-authored-by: Antigravity <noreply@google.com>`

如果两者都参与编写，且各自的改动都包含在同一个提交中，保留两行署名。

## Lint 与分层

- `core/*` 与 `internal/*` 的分层依赖由 depguard（[.golangci.yml](.golangci.yml)）与 [scripts/check-foundation.py](scripts/check-foundation.py)（传递依赖与其他属性）共同强制；提交前运行 `golangci-lint run`（格式化用 `golangci-lint fmt`）。
- [scripts/check-mcp-boundaries.go](scripts/check-mcp-boundaries.go) 检查面向 Agent 的 MCP 输入与输出边界。

## 架构与契约

- 控制面 `/api/*` REST 契约以 [docs/api/openapi.json](docs/api/openapi.json) 为准（说明见 [docs/api/README.md](docs/api/README.md)）；桌面端（`cmd/gateway-desktop`）与终端视图（`cmd/mgw/tui`）仅通过 `/api/*` 与后端通信。
- 包分层、SQLite 存储、并发锁序与 Dev / Stable 渠道隔离以 [docs/design/architecture.md](docs/design/architecture.md) 为准；双 MCP 元工具输入输出边界与追踪字段见 [docs/design/call-flow-and-tracing.md](docs/design/call-flow-and-tracing.md)；安全边界与凭据脱敏不变量见 [docs/design/security-model.md](docs/design/security-model.md)。
- 数据面热点、SQLite 并发索引、控制面条件同步与桌面端大目录（500+ 工具）前端约束以 [docs/design/performance-invariants.md](docs/design/performance-invariants.md) 为准；改动相关路径时不得破坏其中不变量，后续沉淀的新性能约束直接追加到该文档。

## Docs

- 文档只表达代码本身表达不出来的意图、设计取舍、边界与不变量；不在 `docs/` 中维护待办清单或已落地的一次性方案稿。
- 所有 Markdown 本地链接必须使用仓库相对路径，提交前运行 `python3 scripts/check-doc-links.py`。

## Prototypes

- UI / 交互原型设计、本地预览与校验流程遵循 [.agents/skills/prototype/SKILL.md](.agents/skills/prototype/SKILL.md)。
- 原型是 `prototypes/` 下一个长期维护的 Svelte 应用（约定见 [prototypes/README.md](prototypes/README.md)）：通过 `$pages` 加载 `cmd/gateway-desktop/frontend/src/pages/` 的正式页面，`src/explore/` 放原型预览（默认单方案，仅在用户要求对比或存在重大分歧时做多方案对比）；颜色、API 类型与文案从 `internal/sailpalette`、[docs/api/openapi.json](docs/api/openapi.json) 与 Go i18n 目录派生，mock 数据集中在 `src/lib/mock/`，不在单个原型里另造。
- 在开发新界面、调整布局层级、精简文案或修改交互流程时，可先在 `src/explore/` 出单方案预览并遵循 [prototypes/README.md](prototypes/README.md#设计原则) 中的信息层级与降噪规则；定稿后合入共享页面或组件。
- 提交前运行 `python3 .agents/skills/prototype/scripts/verify-prototype.py`（生成文件新鲜度、`svelte-check`、构建与文档链接）。
- 桌面窗口使用 mygo WebView，Sail 组件、共享视图与样式由 [ui/](ui/) 提供；产品页面及桌面数据适配器位于 `cmd/gateway-desktop/frontend/src/`；本地 Dev 运行、打包与桌面验收遵循 [.agents/skills/desktop-dev/SKILL.md](.agents/skills/desktop-dev/SKILL.md)。

## Release

- 应用发版、独立插件发版（`plugin-vX.Y.Z`）、GitHub Releases 流水线与本地 macOS 签名公证遵循 [.agents/skills/release/SKILL.md](.agents/skills/release/SKILL.md)。
- 版本号升级与打标统一通过 [.agents/skills/release/scripts/bump-version.sh](.agents/skills/release/scripts/bump-version.sh) 更新 [internal/buildinfo/profiles.json](internal/buildinfo/profiles.json) 并推送 `v<version>` tag，由 [.github/workflows/release.yml](.github/workflows/release.yml) 完成双端验证后发布。
- 本地签名公证与打包调试使用 [.agents/skills/release/scripts/release-macos-local.sh](.agents/skills/release/scripts/release-macos-local.sh)。
