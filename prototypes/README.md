# Prototypes

MCP Gateway 控制面的长期原型：一个 Svelte 5 + Vite 应用，直接加载 `cmd/gateway-desktop/frontend/src/pages/` 中的页面，并在其上做方案对比。设计与交付流程见 [.agents/skills/prototype/SKILL.md](../.agents/skills/prototype/SKILL.md)。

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
| `#/app/<page>/…` | **当前应用**：直接挂载桌面 Svelte 页面，是讨论新方案时的基线 |
| `#/explore/<id>` | **探索**：进行中的原型预览，默认单方案（整页用 `<DesktopFrame>`），仅在需要对比时用 `<Compare>` |

URL 查询参数承载原型控制，任何画面都能直接分享：`theme=dark`、`lang=en`、`scenario=<id>`、`layout=side|stack|single`、`variant=<id>`。页面底部的深色浮条是原型工具，不是产品界面。

## 单一事实来源

原型不自己发明基础数据，全部从仓库里的权威来源派生：

| 内容 | 来源 | 共享前端中的位置（相对 `cmd/gateway-desktop/frontend/`） |
| --- | --- | --- |
| 颜色、阴影、边框 | [internal/sailpalette/palette.go](../internal/sailpalette/palette.go) | `src/lib/tokens.css`（`npm run gen:tokens` 生成，勿手改） |
| API 数据结构 | [docs/api/openapi.json](../docs/api/openapi.json) | `src/lib/api.d.ts`（`npm run gen:api` 生成，勿手改） |
| 界面文案 | `internal/i18n/locales/zh-CN/*.json` | `t('key')`，与 Go `i18n.T` 同 key、同 printf 语义 |
| 图标 | [palette.go](../internal/sailpalette/palette.go) | `src/lib/icons.ts` + `<Icon name>` |
| 基础组件 | [Sail 组件](../cmd/gateway-desktop/frontend/src/lib/sail) | `src/lib/sail/*`（`Card`、`Button`、`Badge`、`Drawer` …） |
| 描述清洗 | `internal/uitext/description.go` | `src/lib/description.ts` |

## Mock 数据与场景

- `src/lib/mock/` 按领域分文件（`services.ts`、`events.ts`、`scopes.ts` …），每个导出函数都以场景 `ScenarioId` 为第一个参数，类型来自 `types.ts`（OpenAPI 生成）。
- 场景定义在 `scenario.svelte.ts`：`default`、`healthy`、`attention`、`first-run`、`empty`、`dirty`。新增数据时**每个场景都要有合理的回答**，切换场景时所有页面与所有对比方案一起变化。
- 跨领域引用只用稳定 id（服务 `github`、`linear` …，仓库、客户端同理）。
- 方案需要 API 里没有的字段时，在该探索目录里扩展本地类型，不改共享 mock；这个字段就是要交给后端的差距，写进探索的 README。

## 目录

```
src/
  lib/           原型专属的 mock/、ProtoBar、Compare 和 DesktopFrame
  App.svelte     原型入口，从桌面前端加载应用
  explore/<id>/  一个探索：Explore.svelte + README.md，登记在 src/explore/index.ts
scripts/         生成器
```

## 做一次原型预览或方案对比

1. 新建 `src/explore/<id>/`，在 `src/explore/index.ts` 登记。
2. 需求明确时只做一个最终方案组件，整页直接包在 `<DesktopFrame>` 里展示完整尺寸；只有用户明确要求对比或存在重大设计分歧时，才用 `<Compare variants={[…]} />`（整页 `framed` 对比不做三视图并排，优先 `layout=single` 或最多两列）。
3. 方案要改共享组件时，**先复制到探索目录里改**，不动 `lib/` 与 `pages/`；定稿后把胜出方案移入共享页面，删除探索目录。
4. `README.md` 写：要解决的问题、设计取舍、结论、需要的后端字段。

## 设计原则

代码（`internal/sailpalette/palette.go`、`cmd/gateway-desktop/frontend/src/`）是颜色、阴影与布局的单一事实来源；下面只记录代码本身表达不出来的审美与降噪约束：

- **文案减法**：自明的标题不加副标题与常识性解释，仅保留高价值护栏提醒或空状态引导。
- **去套娃列表**：严禁卡片套小卡片；容器内列表使用无外框细分割线行，单行最多 3 个信息锚点，次要元数据收进右侧检视面板。
- **徽标降噪**：在线、只读、放行等常规状态只用状态圆点加柔和灰字；高饱和红/琥珀色只留给写操作风险（`RW`）、待审批、拦截与错误。
- **呼吸感与对齐**：页面区块间距 `24px`、卡片内边距 `20px`；交互控件收拢为 `md`（`32px`）与 `sm`（`28px`）两档，同排控件等高且垂直居中，同排卡片 `stretch` 底边齐平。

## 服务与详情

当前应用的[服务页](../cmd/gateway-desktop/frontend/src/pages/services/Page.svelte)与桌面端共用服务和工具的命名。服务列表与顶部 ⌘K 均可搜索工具，结果打开对应服务的工具检视面板。服务详情分为工具和配置两个标签。
