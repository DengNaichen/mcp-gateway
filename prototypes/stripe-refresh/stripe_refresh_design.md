# Stripe 新版配色对比

交互原型：[stripe-refresh.html](stripe-refresh.html)。当前列复现 [ui_theme.go](../../cmd/gateway-desktop/internal/theme/theme.go) 的 `setSailPalette`；新版列取自 [VoltAgent/awesome-design-md](https://github.com/VoltAgent/awesome-design-md) 中 `design-md/stripe/DESIGN.md` 的颜色与阴影。

## 范围

只比较颜色与阴影。DESIGN.md 描述的是 stripe.com 营销页：300 字重标题、胶囊按钮、渐变网格背景、32px 卡片内边距。这些不适合信息密集的桌面控制面，原型不采用。两列的字号、圆角、间距和组件形状保持一致，与原生端相同。

示例画面为「上游服务」页，覆盖侧栏导航选中项、主次按钮、KPI 卡片、告警条、细分割线列表、状态圆点与徽标、输入框焦点、下拉浮层和深色代码块。两列导航同步切换，可切换并排、单看当前、单看新版三种布局，以及浅深色外观。

## 浅色映射

| Token | 当前 | 新版 | 依据 |
| --- | --- | --- | --- |
| `SailAccent` / `Hover` / `Pressed` | `#635bff` / `#5248f5` / `#4338ca` | `#533afd` / `#4434d4` / `#2e2b8c` | primary / primary-deep / primary-press |
| `SailAccentSoft` / `Border` | `#f5f6ff` / `#d5d2ff` | `#f1efff` / `#cfc8fe` | 由 primary 推导 |
| `SailInkStrong` / `Body` / `Muted` | `#111827` / `#374151` / `#6b7280` | `#0d253d` / `#273951` / `#64748d` | ink / ink-secondary / ink-mute |
| `SailInkFaint` | `#9ca3af` | `#8d9bae` | 由 ink-mute 推导 |
| `SailBorder` | `#e5e9f0` | `#e3e8ee` | hairline |
| `SailBorderStrong`（输入框） | `#cbd5e1` | `#a8c3de` | hairline-input |
| `SailBgSidebar` / `SailBgSubtle` | `#f8fafc` / `#f7f9fc` | `#f6f9fc` | canvas-soft |
| `SailNavyBg` | `#0a2540` | `#0d253d` | ink，深色 mockup 底色 |
| `SailInfo*` | `#e0e7ff` / `#3730a3` | `#eeecff` / `#4434d4` | 与新强调色对齐 |
| `SailCardShadow` | `0 3px 10px rgba(15,23,42,.04)` | `0 1px 3px rgba(0,55,112,.08)` | Level 1 |
| `SailControlShadow` | `0 2px 6px rgba(15,23,42,.07)` | `0 2px 6px rgba(0,55,112,.08)` | shadow-blue |
| `SailFloatingShadow` | `0 6px 18px rgba(15,23,42,.12)` | `0 8px 24px rgba(0,55,112,.08), 0 2px 6px rgba(0,55,112,.04)` | Level 2 |

Success、Warning、Danger、Neutral 状态色不变，DESIGN.md 没有定义语义状态色。

## 深色

DESIGN.md 没有深色规范。新版深色沿用当前 Zinc 中性阶梯与状态色，只把强调色换成由 primary 提亮的 `#7b68ff`（hover `#9082ff`、pressed `#533afd`、soft `#251f4d`、border `#44398f`），信息色同步为 `#211d42` / `#3a3274` / `#b3a8ff`。

## 落地

已采用新版。取值的唯一来源是标准库叶子包 [internal/sailpalette](../../internal/sailpalette/palette.go)（`Light` / `Dark`，颜色为 `#rrggbb` / `#rrggbbaa` 字符串，阴影为分层 `[]Shadow`）：

- 桌面端 [ui_theme.go](../../cmd/gateway-desktop/internal/theme/theme.go) 的 `setSailPalette` 把它解析为 `Sail*` token；阴影经 `applyShadow` 叠加（`mygo/ui` 的 `Shadow` 可多次调用叠加），弹窗与抽屉面板统一走 `applyModalSurface`；窗口原生背景色同样取自 `BgCanvas`。
- 终端控制面 [cmd/gatewayctl/tui/theme.go](../../cmd/gatewayctl/tui/theme.go) 直接引用其字段，只有深色分割线与深色成功描边是终端独有取值。
- OAuth 回调页 [internal/upstream/oauth_page.go](../../internal/upstream/oauth_page.go) 在模板解析前由它生成 CSS 自定义属性。

`prototypes/` 下的 HTML 原型是定稿时的设计快照，不随之同步。
