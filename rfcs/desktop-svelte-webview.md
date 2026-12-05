# RFC：桌面端改用 Svelte（mygo webview），与原型共用一套技术栈

- 状态：待审，审核通过后才开工
- 前置：Svelte 原型分支 `feat/svelte-prototypes` 单独提 PR 并合入
- 范围外：`cmd/mgw/tui`（继续用 Go），网关后端

> [!NOTE]
> 本文是待审方案，不是已实现的事实，所以放在 `rfcs/` 而不是 `docs/`（见 [docs/README.md](../docs/README.md) 约定 3）。实现落地以后，事实部分写进 `docs/design/`，本文删除。

## 1. 为什么要做

现在桌面端用 mygo 原生 `ui` 包（Go 写、GPU 自绘），原型用 Svelte。原型最主要的用途是**把两个方案并排放，比较哪个更好看**。要让这个比较有意义，原型里的画面得和产品一致：

- 原型分支为了"拿当前产品当基线"，逐页复刻了桌面端（`prototypes/src/pages/`），每次桌面端改界面都要手工同步，连行高、间距都要对齐。
- 方案定稿后还要用 mygo `ui` 重写一遍，原型里比较出来的效果在重写时可能走样。

如果桌面端也用 Svelte：

- 原型直接 import 正式页面当基线，复制一份改成方案 B，不用再维护复刻。
- 胜出方案移进产品基本就是挪文件，产品里的样子就是比较时看到的样子。
- UI 代码主要由 agent 写，模型对 Svelte 远比对 mygo `ui` 熟悉（第 5 节的 E8 用来核实这一点）。

原型继续只做探索，**不打包进产品**。

## 2. 目标结构

```
cmd/gateway-desktop/
  main.go 等         Go 宿主：窗口、托盘、菜单、单实例、更新器、内嵌后端、控制 socket
  internal/bindings/ Go → 前端的 binding 服务（见 3.2）
  frontend/          正式界面（Svelte + Vite），mygo build 只嵌入它的 dist
    src/lib/         sail 组件、tokens、图标、i18n、API 客户端
    src/pages/       正式页面
prototypes/          探索（Svelte + Vite），单向 import frontend/src，不打包
```

依赖方向只能是 `prototypes → frontend`。`frontend` 不允许 import `prototypes/` 或任何 mock，用 lint 规则加构建产物检查来保证（见 3.5）。

## 3. 关键设计

### 3.1 前端怎么访问 `/api/*`

打包后页面来源是 `mygo://localhost`（Windows 是 `http://mygo.localhost`）。后端用 Go 的 `CrossOriginProtection`，也不返回 CORS 头（[internal/api/http.go](../internal/api/http.go)），所以页面不能直接 fetch `http://127.0.0.1:<port>/api/*`。开发时 Vite proxy 会掩盖这个问题，所以必须用打包后的 App 验证。

**推荐**：Go 注册一个自定义 scheme（例如 `gw://`），用 `httputil.ReverseProxy` 转发到当前实例的 `UIURL`。

- owned 和 attached 两种模式都能用，动态端口对页面透明。
- 后端的 `protectAccess` 和 `CrossOriginProtection` 不改。
- 代理只接受来自 App 自己页面的请求（`mygo.CallerPage`）；页面导航限制在 App 内，外链交给系统浏览器。
- 信任条件写进 [security-model.md](../docs/design/security-model.md)。

**备选**：用窄的 Go binding 包一层 `apiclient`，只暴露用到的操作。安全面更小，但每加一条 REST 接口都要手写一层，等于再抄一遍 OpenAPI 契约。

**不接受**：关掉 `CrossOriginProtection`，或给 `/api` 开通配 CORS。

### 3.2 Go binding

桌面端不是只通过 `/api/*` 通信：客户端页在桌面进程里直接创建 `clientconfig` 和 `clientplugin`，读写各 Agent 配置、安装插件（[state.go](../cmd/gateway-desktop/internal/app/state.go)），这两个包按 [check-foundation.py](../scripts/check-foundation.py) 属于 local-only。这部分要做成 binding，并且继续留在桌面进程里，不搬进网关。

binding 控制在两个服务以内：

| 服务 | 内容 |
| --- | --- |
| `Desktop` | 连接信息（MCP URL、模式）、`Platform`（主题来源、开机启动、更新检查）、文件对话框、`OpenPath` |
| `Clients` | Statuses / Write / Update / Revoke / Install / Remove / CheckUpdates / VerificationPrompt，加 `clients-changed` 事件 |

Go → 页面的事件：菜单「设置」导航、Cmd+R 刷新数据、复制 MCP URL 的提示、插件更新通知、语言切换。

托盘、菜单、单实例、更新器、钥匙串、OAuth 本来就由 Go 或网关负责，不需要暴露给页面。

### 3.3 原型怎么注入 mock

在传输层替换，页面代码不变：

- `frontend` 只有一个 API 客户端模块（例如 openapi-fetch，`fetch` 可注入），binding 只用 mygo 生成的客户端模块。
- `prototypes` 的 Vite 配置把这两个模块 alias 到 mock 实现，沿用现在按场景组织的 `src/lib/mock/`。
- 场景切换能覆盖 loading、error、empty 等状态；同一套 mock 也用于 vitest。

页面里的模块级状态（比如概览抽屉）要改成按挂载实例创建，否则并排对比时两个方案会共享状态。

### 3.4 和 `mgw tui` 共用的逻辑

`uitext`（描述清洗）、`tracetask`（trace 分段）、telemetry 概览聚合目前桌面端和 TUI 都在用。处理方式：

- 能变成 API 字段的推进网关（已有先例：readiness 判断已经搬进网关）。
- 留在两端的纯展示规则（如描述清洗），加一份共享的 golden 用例 JSON，Go 测试和 vitest 都跑。

### 3.5 安全护栏

页面可以调用所有 binding，而 `Clients` 能写本地 Agent 配置。上游工具描述、错误信息是外部可控文本，只要有一处被当 HTML 渲染，就可能从 XSS 走到篡改本地配置。护栏用结构保证，不靠约定：

- CSP：`default-src 'self'; connect-src gw:`（需核实 mygo 的注入方式）。
- lint 禁止 `{@html}`，只给图标组件开白名单。
- lint 禁止 `frontend/` import `prototypes/` 和 mock；CI 检查生产产物里没有 mock 标记字符串。
- 生产包关闭右键菜单和 Web Inspector。

### 3.6 窗口生命周期

现在关窗只是隐藏（[desktop.go](../cmd/gateway-desktop/internal/desktop/desktop.go) 的 `OnClose`）。换成 webview 后，打开过一次窗口，WebKit 辅助进程就会常驻。内存增加可以接受，默认保持「隐藏保活」，重开不用冷启动。

## 4. 阶段

```mermaid
flowchart LR
  P["原型 PR 合入"] --> E["阶段 0：一天实验"]
  E -->|全部通过| D["阶段 1：Dev 渠道并行"]
  E -->|E1/E4/E6 任一否决| N["放弃迁移，原型删掉逐页复刻"]
  D --> C["阶段 2：切换并删除 Go UI"]
```

**阶段 0：一天实验**，单独分支，不合入。见第 5 节。

**阶段 1：Dev 渠道并行。** 用启动开关（环境变量）在 Dev 渠道打开 webview 窗口，把原型的页面逐页接上真实数据。期间原生 UI 只修 bug、不加新功能，定好时间盒。

**阶段 2：切换。** 达到功能对等后改为默认，同一波删掉 Go UI、`theme/components.go`、对应的 depguard 规则，更新 AGENTS.md、desktop-dev skill、`verify-desktop-theme.py`（控制 socket 的 `/view`、`/theme` 改为向页面发事件）、CI（接入 Node、`svelte-check`、vitest）。Go UI 测试按职责迁移，原有断言带过去。不留兼容层。

## 5. 一天实验与判据

**所有测量都在 `mygo build` 打包出来的 Dev App 上做**，原生版也打包测一遍作基线。

流程：概览页加载真实数据 → 点开一条待审批 → 拒绝它 → 关窗 → 从托盘重开 → 用独立 API 读回结果。原型里用同一个概览页做一次 A/B 对比。

| # | 测什么 | 通过 | 否决 |
| --- | --- | --- | --- |
| E1 | API 访问：打包后 GET + 一次写操作，owned 和 attached 都测；重复操作已决定的审批要显示后端真实结果；另一渠道数据目录零变更 | 后端保护不改，只加一个信任条件写得清楚的代理 | 必须关掉跨源保护、开通配 CORS；或串库、假成功 |
| E2 | binding 往返：`Clients.Statuses` 一次调用，加一个 Go → 页面事件 | 生成的 TS 客户端类型正确，事件能到达 | 需要手写协议或绕开生成的客户端 |
| E3 | 常驻内存（只记录，不设门槛）：主进程加全部 `com.apple.WebKit.*` 进程合计，分打开空闲 5 分钟、隐藏 5 分钟、重开 10 次后 | 记录数字；隐藏期间没有页面轮询；反复开关没有持续增长（泄漏） | 反复开关后内存持续增长且修不掉 |
| E4 | 速度：各 10 次取中位数和最慢值 | 冷启动到有数据可交互比原生慢 ≤ 300 ms；托盘重开 ≤ 250 ms | 明显超标且找不到可修的原因 |
| E5 | 观感：系统字体、滚动（禁 body 橡皮筋）、明暗切换、隐藏标题栏下的红绿灯对齐、最小窗口 960×620、Tab 焦点、中文输入、深色首屏无白闪 | 都能用 CSS 或配置修好 | 字体渲染或滚动有修不掉的明显劣化 |
| E6 | 原型复用：原型用传输层 mock import 正式概览页并做 A/B 对比，HMR 正常；改一次共享卡片样式，产品和原型同时生效；产物里 grep mock 标记 | 页面零修改，视图只改一处，产物里没有 mock | 必须为原型改页面结构，或 mock 混进产物 |
| E7 | Windows 冒烟（当天做不完就作为阶段 2 的硬门槛）：Win11 能跑；Win10 未装 WebView2 时 | 能跑；缺 runtime 时有明确引导 | 白屏或崩溃，安装器也解决不了 |
| E8（可选） | 同一个小改动（服务列表加一列，带 i18n 和测试），让 agent 分别在 mygo `ui` 和 Svelte 里做 | Svelte 的迭代轮次或返工明显更少 | 差别不明显，"agent 更熟 Svelte"这条理由不成立 |

**总判据**：E1、E4、E6 任一否决就放弃迁移，改为在原型里删掉逐页复刻、用截图做基线。E5、E7 的问题如果能修，记入阶段 1 计划。

## 6. 风险

| 严重度 | 风险 | 应对 |
| --- | --- | --- |
| 高 | webview 访问 `/api` 触碰安全边界 | 3.1 的 scheme 代理，写进 security-model |
| 高 | 可信页面 + 本地写 binding 形成注入面 | 3.5 的 CSP 和 lint |
| 高 | 迁移期两套 UI 并存，又回到改两遍 | 阶段 1 定时间盒，原生端冻结新功能 |
| 中 | 和 TUI 的逻辑分叉成 Go/TS 两份 | 3.4：推进网关，或共享 golden 用例 |
| 中 | Windows 10 需另装 WebView2 | E7；安装器处理 runtime |
| 低 | 隐藏窗口后的常驻内存 | 可以接受；E3 只记录数字并排查泄漏 |
| 低 | macOS 12 上 WebKit 版本偏旧 | Vite 显式设置 `build.target`，最低系统上实测 |
| 低 | dev 与打包后 localStorage 不共享 | 偏好继续存在 Go 侧（现状如此） |

## 7. 需要拍板

1. API 访问方式：scheme 代理（推荐）还是窄 binding。
2. 试点方式：整个窗口用 webview（推荐，阶段 1 本来就是并行窗口），还是先在原生窗口里嵌一个 `ui.WebView` 页面。
3. 阶段 1 的时间盒长度。

已定：webview 增加的内存可以接受，不设门槛。

## 附：方案来源

初稿经两个不同家族的模型独立审核（Claude 与 GPT），结论都是"有条件赞成"。本文已吸收审核中核实过的修正：桌面端存在不走 `/api` 的本地写操作、webview 的跨源限制、隐藏窗口导致常驻内存、Windows WebView2、和 TUI 的逻辑分叉。
