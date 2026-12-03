# 文档索引

`docs/` 按读者目的分层组织，区分上手操作、内部设计与接口契约，避免同一份表格或约束在多处重复维护。

## 分层导航

| 层级 | 路径 | 内容 |
| --- | --- | --- |
| 入口 | [README.md](../README.md) | 项目简介、正式版安装、源码启动、控制台概览与文档地图 |
| 入口 | [AGENTS.md](../AGENTS.md) | 仓库协作规范、工作树、Lint、Roster 与发版硬约束 |
| L1 使用指南 | [guides/clients-and-cli.md](guides/clients-and-cli.md) | 6 大客户端插件、MCP 接入、`gatewayctl`、`gatewayctl tui` 与 Decisions 模型档案 |
| L1 使用指南 | [guides/upstreams.md](guides/upstreams.md) | MCP stdio / 浏览器 OAuth、OpenAPI 原生 HTTP 映射、受控 `gh` CLI、`gateway-sshlogs` 与 MCP 市场 |
| L1 使用指南 | [guides/scopes-and-guardrails.md](guides/scopes-and-guardrails.md) | 仓库绑定、`gateway-hook`、静态策略、审批队列、Skill 准入与 Keychain 凭据脱敏 |
| L1 使用指南 | [guides/maintenance.md](guides/maintenance.md) | OpenAPI / MCP 确定性同步、Webhook、Pi + Docker 编码沙箱、独立验收与回退 |
| L2 设计文档 | [design/architecture.md](design/architecture.md) | 三层平面、包依赖 DAG、并发锁序、17 张 SQLite 表与 Dev / Stable 渠道隔离 |
| L2 设计文档 | [design/call-flow-and-tracing.md](design/call-flow-and-tracing.md) | 端到端调用时序、双 MCP 元工具边界与 OTel / tooltrace 追踪 |
| L2 设计文档 | [design/routing.md](design/routing.md) | 本地 BM25F 默认发现与 Decisions 三步路由策略 |
| L2 设计文档 | [design/security-model.md](design/security-model.md) | 本机回环、`scope.key`、策略 / Skill / 受控 CLI 信任边界与脱敏不变量 |
| L2 接口契约 | [api/README.md](api/README.md) / [api/openapi.json](api/openapi.json) | 控制面 `/api/*` OpenAPI 3.1 契约与生成校验流程 |
| L2 接口契约 | [../plugins/contract/README.md](../plugins/contract/README.md) | App 与客户端插件的契约快照、插件 API 级别与兼容矩阵 |
| L3 评测记录 | [../evals/routing/NOTES.md](../evals/routing/NOTES.md) | 路由策略实验记录与题集约束 |
| L3 评测记录 | [../evals/context/tool-context-measurement.md](../evals/context/tool-context-measurement.md) | 工具目录与 MCP `tools/list` 上下文 token 估算 |
| L3 UI 原型 | [../prototypes/README.md](../prototypes/README.md) | 桌面端、CLI TUI 与各功能页原型及设计规范 |
| L3 维护 Skills | [../.agents/skills/](../.agents/skills/) | 面向仓库维护者的流程规范（[git-workflow](../.agents/skills/git-workflow/SKILL.md)、[desktop-dev](../.agents/skills/desktop-dev/SKILL.md)、[prototype](../.agents/skills/prototype/SKILL.md)、[release](../.agents/skills/release/SKILL.md)、[routing-eval](../.agents/skills/routing-eval/SKILL.md)） |

## 文档维护约定

1. **职责正交**：使用步骤、命令参数与故障排查写在 `docs/guides/`；内部机制、不变量与数据模型写在 `docs/design/`；带时间背景的评测数据留在 `evals/`；界面布局与交互原型留在 `prototypes/`。
2. **单一事实来源**：
   - 控制面 REST 路由、字段与错误结构以 [docs/api/openapi.json](api/openapi.json) 为准，由契约测试守护，不在其他文档重复维护接口清单。
   - 包分层、17 张 SQLite 表结构、锁序与 Dev / Stable 渠道隔离以 [docs/design/architecture.md](design/architecture.md) 为准，版本号与渠道常量以 [internal/buildinfo/profiles.json](../internal/buildinfo/profiles.json) 为准。
   - 面向 Agent 的双 MCP 元工具输入输出边界与追踪字段以 [docs/design/call-flow-and-tracing.md](design/call-flow-and-tracing.md) 为准。
   - 本地 BM25F 与 Decisions 三步路由策略以 [docs/design/routing.md](design/routing.md) 为准。
   - 安全边界与脱敏不变量以 [docs/design/security-model.md](design/security-model.md) 为准。
3. **不在文档中维护待办清单**：未完成需求、迭代计划与缺陷统一记录在 Roster（见 [AGENTS.md](../AGENTS.md#roster)），`docs/` 只描述当前代码库已实现的事实。
4. **链接校验**：仓库内所有 Markdown 链接一律使用相对路径（禁止使用 file URI 或本机绝对路径），修改后运行 `python3 scripts/check-doc-links.py` 校验。
