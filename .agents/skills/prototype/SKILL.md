---
name: prototype
description: "管理 mcp-gateway 的 UI / 交互原型设计、本地预览启动与校验流程。在开发新界面、调整布局层级、精简文案、修改交互流程或新增/验证 prototypes/ 下的原型与设计规范时使用。"
---

# Prototype

本 skill 拥有 `mcp-gateway` 控制面的原型迭代、本地预览与校验流程。原型是 `prototypes/` 下一个长期维护的 Svelte 5 + Vite 应用，目录、单一事实来源与对比流程见 [prototypes/README.md](../../../prototypes/README.md)。定稿后按 [desktop-dev](../desktop-dev/SKILL.md) 验证桌面端 `cmd/gateway-desktop/`。

## 何时先做原型

以下改动可先在 `prototypes/src/explore/` 里做交互预览，再改 `cmd/gateway-desktop/`：

- 新增一级页面、子视图、弹窗或抽屉；
- 调整现有页面的信息层级、列表行密度、状态呈现或主要操作入口；
- 修改跨页面跳转、筛选联动、作用域切换或空/异常态反馈流程；
- 精简文案，验证超长或 Markdown 混排的上游数据的展示效果。

### 单方案优先，按需才做对比

- **默认只做一个最终方案**：用户需求已经明确时，直接在 `src/explore/<id>/` 提供**单个完整尺寸的方案预览**（整页用 `<DesktopFrame>`，不套多列 `<Compare>`），让用户能看清细节并直接验证交互。
- **仅在必要时做方案对比**：只有当用户**明确要求做对比方案**，或对关键交互/信息架构存在**重大分歧**需要权衡互斥方向时，才使用 `<Compare>` 提供多方案对比。
- **禁止三视图并排整页**：整页桌面原型（`framed`）并排超过两个方案会缩得看不清；需要对比多个整页方案时，默认使用单视图切换（`layout=single`）或最多两列，不默认铺三视图。

## 两个区域

- `$pages/` 直接引用桌面端 `cmd/gateway-desktop/frontend/src/pages/` 的页面，作为对比基线。
- `src/explore/<id>/`：**探索**。需求明确时直接放单个方案组件（整页用 `<DesktopFrame>`）；仅在需要对比时才用 `<Compare>`，并配 `README.md` 写问题、取舍、结论和后端差距。

## 设计与数据规则

1. **只用权威来源**：颜色用 `var(--sail-*)`（由 `internal/sailpalette` 生成），文案用 `t('key')`（读 Go i18n 目录），数据类型来自 `docs/api/openapi.json` 生成的 `api.d.ts`，基础组件用 `ui/src/sail/`。生成文件不手改，改源头后 `npm run gen`。
2. **共享 mock 只扩不造**：数据从 `src/lib/mock/` 取，按场景（`default`、`healthy`、`attention`、`first-run`、`empty`、`dirty`）回答。新数据加进对应领域文件，每个场景都要有合理的值。方案需要 API 里没有的字段时，在探索目录里扩展本地类型，并写进该探索的 README，作为后端差距。
3. **探索不改共享代码**：方案要改 `lib/` 或 `pages/` 里的组件时，先复制到探索目录里改。定稿后将胜出方案移到产品的共享目录，删除探索目录。
4. **设计语言**：沿用 [prototypes/README.md](../../../prototypes/README.md#设计原则) 与 [palette.go](../../../internal/sailpalette/palette.go)：
   - 自明的标题不加副标题和常识性解释；
   - 列表用细分割线行，不套卡片；一行最多 3 个信息点，次要信息放进右侧检视面板；
   - 在线、只读等常规状态用圆点加灰字，高饱和颜色只留给写操作风险（`RW`）和错误告警；
   - 用 `dirty` 场景检查超长文本和 Markdown 混排描述的展示效果。

## 本地预览

```sh
cd prototypes
npm install          # 首次
npm run dev          # http://127.0.0.1:5173；--port <n> 指定端口
```

- 用 URL 参数切换原型状态：`#/app/services?scenario=attention&theme=dark`、`#/explore/<id>?layout=single&variant=b`。
- Agent 在后台启动预览用于截图时，记下进程 PID，验收后按 PID 停止，不留孤儿进程。

## 校验

提交前运行（CI 在 `ui/`、`prototypes/`、OpenAPI 契约、`internal/sailpalette`、`internal/i18n/locales` 变更时也会运行）：

```sh
python3 .agents/skills/prototype/scripts/verify-prototype.py
```

[verify-prototype.py](scripts/verify-prototype.py) 依次检查：生成文件与源头一致（`tokens.css`、`api.d.ts`）、每个探索有 `README.md`、`svelte-check` 零错误零警告、`vite build` 成功、Markdown 链接有效，并运行 UI SDK 的依赖边界、单元测试、离线安装检查及桌面回归测试。

## 桌面交付

在 `cmd/gateway-desktop/frontend/src/` 更新共享实现。通过 [desktop-dev](../desktop-dev/SKILL.md) 的 `make package` 与 `verify-desktop-theme.py` 验证打包后的应用。生产构建从 `src/data/` 获取真实数据，场景和 A/B 对比由原型独立加载。
