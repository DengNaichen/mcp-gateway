# Prototypes

MCP Gateway 控制面的长期原型：一个 Svelte 5 + Vite 应用，复刻当前桌面端（`cmd/gateway-desktop/`）的每一页，并在其上做方案对比。设计与交付流程见 [.agents/skills/prototype/SKILL.md](../.agents/skills/prototype/SKILL.md)。

```sh
cd prototypes
npm install
npm run dev        # http://127.0.0.1:5173
npm run check      # svelte-check，零错误零警告
npm run build      # 静态产物 dist/，可离线打开
npm run gen        # 重新生成 tokens.css 与 api.d.ts
```

## 两个区域

| 路由 | 内容 |
| --- | --- |
| `#/app/<page>/…` | **当前应用**：与桌面端逐页对齐的复刻，是讨论新方案时的基线 |
| `#/explore/<id>` | **探索**：进行中的方案对比，通常是一个 `<Compare>` |

URL 查询参数承载原型控制，任何画面都能直接分享：`theme=dark`、`lang=en`、`scenario=<id>`、`layout=side|stack|single`、`variant=<id>`。页面底部的深色浮条是原型工具，不是产品界面。

## 单一事实来源

原型不自己发明基础数据，全部从仓库里的权威来源派生：

| 内容 | 来源 | 原型中的位置 |
| --- | --- | --- |
| 颜色、阴影、边框 | [internal/sailpalette/palette.go](../internal/sailpalette/palette.go) | `src/lib/tokens.css`（`npm run gen:tokens` 生成，勿手改） |
| API 数据结构 | [docs/api/openapi.json](../docs/api/openapi.json) | `src/lib/api.d.ts`（`npm run gen:api` 生成，勿手改） |
| 界面文案 | `internal/i18n/locales/zh-CN/*.json` | `t('key')`，与 Go `i18n.T` 同 key、同 printf 语义 |
| 图标 | [theme.go](../cmd/gateway-desktop/internal/theme/theme.go) | `src/lib/icons.ts` + `<Icon name>` |
| 基础组件 | [theme/components.go](../cmd/gateway-desktop/internal/theme/components.go) | `src/lib/sail/*`（`Card`、`Button`、`Badge`、`Drawer` …） |
| 描述清洗 | `internal/uitext/description.go` | `src/lib/description.ts` |

## Mock 数据与场景

- `src/lib/mock/` 按领域分文件（`services.ts`、`events.ts`、`scopes.ts` …），每个导出函数都以场景 `ScenarioId` 为第一个参数，类型来自 `types.ts`（OpenAPI 生成）。
- 场景定义在 `scenario.svelte.ts`：`default`、`healthy`、`attention`、`first-run`、`empty`、`dirty`。新增数据时**每个场景都要有合理的回答**，切换场景时所有页面与所有对比方案一起变化。
- 跨领域引用只用稳定 id（服务 `github`、`linear` …，仓库、客户端同理）。
- 方案需要 API 里没有的字段时，在该探索目录里扩展本地类型，不改共享 mock；这个字段就是要交给后端的差距，写进探索的 README。

## 目录

```
src/
  lib/           共享：tokens、i18n、router、Icon、sail/ 基础组件、mock/、shell/（侧栏、顶栏）、Compare、DesktopFrame
  pages/<page>/  当前应用的一页：Page.svelte（接收 path）+ nav.ts（侧栏徽标），页内私有组件放同目录
  explore/<id>/  一个探索：Explore.svelte + README.md，登记在 src/explore/index.ts
design/          已定稿的设计规范文档（历史决策与降噪规则）
scripts/         生成器
```

## 做一次方案对比

1. 新建 `src/explore/<id>/`，在 `src/explore/index.ts` 登记。
2. 每个方案一个组件（`A.svelte`、`B.svelte`）；以当前应用为基线时，直接把 `$pages/...` 的组件作为「当前」方案放进去。
3. `Explore.svelte` 里用 `<Compare variants={[…]} />`；整页方案加 `framed`，会放进按比例缩放的桌面窗口里并排。
4. 方案要改共享组件时，**先复制到探索目录里改**，不动 `lib/` 与 `pages/`；定稿并落到桌面端之后，再把胜出方案同步回 `pages/`，然后删掉这个探索目录。
5. `README.md` 写：要解决的问题、每个方案的取舍、结论、需要的后端字段。

## 对齐规则

- `pages/` 只复刻桌面端**已经实现**的样子：布局数值（padding、gap、字号、字重、圆角）照抄 Go 代码，颜色只用 `var(--sail-*)`，文案只用 `t()`。
- 桌面端改了界面，`pages/` 同步改；`pages/` 与桌面端不一致时，以桌面端为准。
- 走查时按同一个操作顺序打开桌面端和原型，比对默认可见内容、展开后的面板、跨页跳转，以及返回页面后保留的状态。
- 新想法不直接改 `pages/`，走 `explore/`。

## 设计规范

已定稿的设计决策与降噪规则。

| 文档 | 内容 |
| --- | --- |
| [control_plane_design.md](design/control_plane_design.md) | 控制面整体信息层级、降噪与列表规范 |
| [observability_split_design.md](design/observability_split_design.md) | 调用追踪与审计日志拆分、瀑布图 |
| [credentials_design.md](design/credentials_design.md) | 凭据保存、恢复、清除与 OAuth 反馈 |
| [oauth_callback_design.md](design/oauth_callback_design.md) | OAuth 浏览器回调页 |
| [settings_design.md](design/settings_design.md) | 设置页 |
| [tool_updates_design.md](design/tool_updates_design.md) | 工具更新审阅 |
| [stripe_refresh_design.md](design/stripe_refresh_design.md) | Stripe 新版配色 |
| [elevation_design.md](design/elevation_design.md) | 控件阴影 |
| [cli_tui_design.md](design/cli_tui_design.md) | `mgw tui` 终端控制面 |

## 服务与详情

当前应用的[服务页](src/pages/services/Page.svelte)与桌面端共用服务和工具的命名。服务列表与顶部 ⌘K 均可搜索工具，结果打开对应服务的工具检视面板。服务详情分为工具和配置两个标签。

[服务与详情 HTML 原型](service-detail/service-detail.html)记录了这次重构的设计稿。
