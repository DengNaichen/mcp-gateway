# gatewayctl tui · SSH 终端控制面

状态：已实现（[`cmd/gatewayctl/tui/`](../../cmd/gatewayctl/tui)，入口 [`cmd/gatewayctl/tui_cmd.go`](../../cmd/gatewayctl/tui_cmd.go)）。

网关跑在远程 Linux 主机上时，运维人员通过 SSH 操作，没有桌面端。`gatewayctl tui` 是桌面端在终端里的对应物：同一套 `/api` HTTP 契约、同一套就绪度分诊和观测模型，按终端的约束重新排版。脚本和管道继续用 `gatewayctl list | search | schema | call` 的 JSON 输出。

沿用的设计：[control_plane_design.md](../control-plane/control_plane_design.md)（就绪度三层解耦、仓库矩阵、零信任审批）、[observability_split_design.md](../observability-split/observability_split_design.md)（调用追踪与审计日志拆分、30% 间隙压缩）、[credentials_design.md](../credentials/credentials_design.md)（凭据不回显、易失存储提示）。

## 1. 信息架构

七个一级视图，单行顶栏，数字键或 `g <字母>` 直达：

| 键 | 和弦 | 视图 | 主要任务 | 徽标 |
| --- | --- | --- | --- | --- |
| `1` | `g o` | Overview | 待审批横条、4 个 KPI、12 小时 × 15 分钟请求脉冲、最近活动、就绪度 / 热门工具（`v` 切换） | 无 |
| `2` | `g s` | Services | 四桶分诊（需处理 → 待检查 → 就绪 → 已停用）、首屏诊断、服务内工具、CLI 与 Skill 白名单、凭据、无头 OAuth | 红色 `●N`，仅当需处理 > 0 |
| `3` | `g c` | Tools | 跨服务工具目录，`All / Writable RW / Disabled`，启用与 RO/RW，结构化描述和 JSON Schema | 无 |
| `4` | `g r` | Scopes | 仓库 × 服务授权矩阵（`*` 置顶）、单仓库工具子集、绑定观测到的仓库、`enforce`、Deny / Approve 规则、Hook 片段 | 无 |
| `5` | `g t` | Traces | 按 `trace.group` 分组的 Agent 回合、Sentry 式瀑布图、步骤检查器 | 无 |
| `6` | `g a` | Audit | 顶部固定待审批队列（本地 1 秒倒计时）+ 请求账本，默认隐藏连接握手 | 红色 `●N`，仅当待审批 > 0 |
| `7` | `g m` | Models | 模型配置切换、只读 Ping、掩码 API Key 编辑、身份与凭据持久性诊断 | 琥珀 `◐`，未配置或 Ping 失败时 |

不做的内容：审批不单独成页（放在 Audit 顶部，另有全局 `A` 和 Overview 横条）；不做 Clients 页（插件安装用 `gatewayctl plugin`，Hook 片段在 Scopes 按 `s`）；MCP 市场、路由沙盒、维护产物对比留到之后。

## 2. 视觉系统

- 画布不设背景色（`lipgloss.NoColor{}`），保留终端自身主题、透明度和 SSH 重绘速度。填充只用于选中行、风险药丸、代码块和浮层。
- 配色从 [`ui_theme.go`](../../cmd/gateway-desktop/internal/theme/theme.go) 的 Sail 令牌一一映射为 `lipgloss.AdaptiveColor`，绑定到程序自己的 `*lipgloss.Renderer`，不改全局状态。
- 主题判定不阻塞 SSH：`NO_COLOR`、`TERM=dumb` 或 `-no-color` 直接单色；`-theme dark|light` 或 `GATEWAY_TUI_THEME` 直接使用；`auto` 发送 OSC 11 + DA1 查询，硬上限 80 ms，超时回落到深色。运行中 `T` 切换明暗。
- 降噪：不画外框、不嵌套卡片，分组只用一条 `─` / `│` 细线，浮层用圆角边框。状态用安静的点（`● 就绪`、`◐ 待检查`、`○ 停用`，单色下错误为 `✕`）；彩色药丸只留给 `RW`、`APPROVE`、`DENY`、`ERR`。列表行最多三个锚点：标识、一句原因、右侧时间或动作。
- 描述清洗与桌面端共用 [`internal/uitext`](../../internal/uitext)：列表行用 `CleanDescriptionSummary`，检查器用 `ParseStructuredDescription`（首句、要点、参数）。所有外部字符串在渲染时剥离 ANSI / OSC / DCS / C1 控制序列、双向覆盖字符和换行。
- 鼠标上报默认关闭，终端原生选择始终可用；`z` 把当前窗格放大到整屏、去掉竖线，便于选中多行 JSON 或 URL。

| 宽度 | 布局 |
| --- | --- |
| `>= 120` 列 | 完整标签，主从双栏（主栏 42%，夹在 42..54 列） |
| `80..119` 列 | 紧凑标签；Services / Tools / Audit / Models 保留双栏，Traces 改为顶部回合选择器 + 全宽瀑布图 |
| `< 80` 列 | 单栏，`Enter` 推入详情，`Esc` 返回原位置；是否推入由焦点决定，缩窄窗口时输入焦点始终在可见窗格上。低于 `60×16` 只显示尺寸提示，此时除 `q` / `Ctrl+C` 外的按键一律忽略，看不见的浮层不会被提交 |

```text
 1 Overview  2 Services ●3  3 Tools  4 Scopes  5 Traces  6 Audit ●1  7 Models      127.0.0.1:8788 · v0.9.0  ● Live
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
◐ 1 pending approval  claude · mcp-gateway · gh / pr.merge  27m 42s left                                [a] Review
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
Requests · 12h              │ Discovery hit              │ Ready services             │ Enabled tools
513                         │ 100%                       │ 1/5                        │ 6
5 errors · recorded activity │ p50 412ms · 2 queries      │ 3 need attention           │ on enabled services

Request pulse                                                                    12 hours · 15 min buckets · ! errors
!          !          !          !          !
·▃▆█▂▅▇▂▄▇▁▃▆█▃▅█▂▄▇▁▄▆·▃▆█▂▅▇▂▄▇▁▃▆█▃▅█▂▄▇▁▄▆·▃
00:00                                      12:00
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
Recent activity                                          7 │ Service readiness                           [v] top tools
> ● Execute  sentry.list_issues          ERR  1.20s  11:55 │   ● GitHub                          Missing GITHUB_TOKEN
  ◐ Execute  gh.pr.merge                   APPROVE   11:40 │   ● Linear                        OAuth sign-in required
```

## 3. 键盘

输入分三层：浮层 / 文本框 → `/` 过滤 → 浏览键。文本框里所有可打印键都是数据，多行粘贴不会触发快捷键或提交。`Esc` 每次只退一层（浮层、过滤、放大、跨页跳转、推入的详情、详情焦点），从不退出程序；`Ctrl+C` 在任何层都退出并恢复终端。

全局键：`1-7` / `g <字母>` 切换视图，`Tab` 切换窗格，`h j k l` 与方向键，`g g` / `G` 首尾，`/` 过滤，`Enter` 查看，`A` 最新待审批，`z` 放大，`r` 刷新，`T` 明暗，`?` 当前视图的按键说明，`q` 退出。

## 4. SSH 工作流

- **凭据（Services `c`）**：每个字段从第一个按键起就是 `EchoPassword`，粘贴同样掩码，末尾换行自动去掉。已保存的值从不读取或预填。未动过的字段不进 `PUT /api/servers/{id}/credentials`；清除已保存的值用 `Ctrl+D` 显式标记。`Enter` 保存并测试，`Ctrl+S` 只保存。写请求被接受（未断线、同一目标没有在途写入）之后才锁定表单并清空草稿，被拒时草稿保留；关闭浮层或程序以任何方式退出时也会清空。失败时只显示 HTTP 状态和错误码，从不显示网关的错误消息：上游可能回显值的片段、短值或转义形式。`persistent == false` 时提示“仅保存在网关内存中，重启后丢失”。修复后同一服务移入就绪桶时，选中项保持在原服务上，底栏显示 “Moved to Ready”。
- **无头 OAuth（Services `o`）**：`POST /oauth/start` 返回授权链接，浮层完整换行显示，带倒计时；`y` 通过 OSC 52 复制（`$TMUX` 下包一层 DCS 透传），`u` 改为无边框整屏显示以便原生选择。在本机浏览器授权后，把地址栏里的 `http://127.0.0.1:<port>/callback?code=…&state=…` 整段粘进掩码输入框，`Enter` 调用 `POST /oauth/complete`，成功后按 ID 同步该服务（`POST /api/servers/{id}/sync`）来验证连接，不重新提交服务定义。完成失败时同样只显示状态和错误码，单独回显的 `code` 或 `state` 也不会出现在画面上。`y` 复制的是校验过（绝对 http(s) 地址）并清洗过的、与画面一致的链接。等待期间每 2 秒读一次凭据状态，已用 `ssh -L` 转发回调端口时无需粘贴即可完成。会话过期后 `Enter` 失效，`s` 重新开始。
- **审批（Audit `a` / `d`，Traces `a`，全局 `A`）**：浮层显示请求者、仓库、动作、RO/RW、规则、脱敏参数和倒计时，备注框获得初始焦点。提交期间重复 `Enter` 不会再发请求；倒计时归零后操作自动禁用。遇到 `approval_invalid`、404、冲突或响应丢失时，先 `GET /api/approvals/{id}` 读回权威状态再显示，不会自动重试；读回也失败时决定状态未知，操作保持禁用，`Ctrl+R` 重新读回，成功前不会再次启用。
- **Traces ↔ Audit**：回合内先合并重叠的根请求区间，再标记 `>= 300 ms` 的网关外间隙；压缩模式下每段间隙显示为 `min(D, max(1ms, 0.30 × 网关覆盖时间))`，`x` 切换真实线性时间轴。被拦截或等待审批的执行没有 `upstream.call` 子行。瀑布图上按 `e` 打开对应审计事件，若当前过滤会隐藏它则暂时挂起过滤；`Esc` 恢复过滤、光标和展开状态并回到原页。审计事件上按 `t` 打开所在回合并选中该请求；没有回合 ID 的事件说明原因。
- **仓库矩阵（Scopes）**：`Space` 授予或撤销（新授权默认 `ro`），`w` 切换 `ro` / `rw` 并保留工具子集，`Enter` 编辑单仓库工具子集（`r` 只选只读工具）。按键时按画面记下目标状态（授予 / 撤销、`ro` / `rw`），而不是对网关的最新值取反：另一位管理员已经做了同样的修改时，不会被反转回去。继承 `*` 的仓库第一次编辑时先复制完整的有效授权（含 `tool_ids`）再改一处；撤销最后一个服务保存显式空规则，避免悄悄回到继承。每次保存前重读 `GET /api/scopes` 并在其上重放这一处修改；结果与现状相同则不写入，继承关系保持不变。工具子集里显式列表即使勾选了当前全部工具也保持为显式列表；授予全部工具（包括以后导入的）是单独的选项 `u`。`b` 绑定观测到的仓库，`e` 切换 `enforce`（关闭前确认，并说明关闭后普通请求进入兼容模式：仓库授权和全局默认都不再检查，只剩 Deny / Approve 规则），`p` 进入规则列表（`Space` 启停、`x` 删除），`s` 打开 Hook 片段（`y` 复制画面上显示的清洗后片段，仅在当前所选 Agent 的片段加载成功后可用）。
- **连接测试（Services `t`）**：MCP 服务按 ID 同步工具（`POST /api/servers/{id}/sync`），不会用刚读到的定义覆盖并发的停用或修改；同步结果在本地代替更早的检查结果参与就绪度判断。其他类型只能用 setup 检查，它会先保存所发送的定义，界面上标注为 “re-saves the definition”。
- **展示脱敏**：服务的 endpoint 与模型 Base URL 去掉 userinfo、query 和 fragment；命令参数中带凭据选项时整体显示为 `[redacted]`，带认证信息的 URL 参数单独替换，规则与 `gatewayctl` 的 server 输出共用 [`cmd/gatewayctl/internal/redact`](../../cmd/gatewayctl/internal/redact/redact.go)。编辑模型配置时 Base URL 输入框只预填去掉私密部分的地址；不改动该字段保存时沿用原地址（含私密部分），新填写的地址若含凭据则拒绝。

## 5. 运行时

| 资源 | 轮询 |
| --- | --- |
| `/api/health` | 5 秒；断线后按 1、2、4、8、16、30 秒退避 |
| 待审批 | 5 秒，Audit 可见时 2 秒；倒计时在本地每秒计算，不发请求 |
| 活动事件 | Overview / Traces / Audit 可见时 3 秒（`after` 游标增量），否则 15 秒 |
| 服务、工具、检查结果 | Overview / Services / Tools 可见时 15 秒，否则 60 秒；凭据状态随后并发读取，最多 4 个 |
| `/api/bootstrap` | 启动时一次，之后只在 Overview 可见时每分钟一次（仅取脉冲） |
| Scopes / Models | 可见时 30 秒，进入时按需 |

- 每个资源槽有单调递增的序号和独立的 `context.CancelFunc`；新请求取消旧请求，迟到的旧响应直接丢弃。列表光标按资源 ID 记录，刷新不会跳动。
- 浮层打开时只做存活检查，并丢弃打开前已在途的列表读取，列表不会在操作者手下变化；关闭后刷新一次当前视图。
- 写请求和它的完成回调绑定当时的网关实例与数据集（epoch）；实例或 `DataIdentity` 变化后迟到的完成结果直接丢弃，不会写入已重置的状态，也不会对替换后的网关发起后续检查。
- 活动事件的增量游标在读取历史之前从网关取得（`after` 设为日志末尾之后的时间戳，取回当前提交位置），读取历史期间提交的事件不会被跳过；不使用本机时钟。
- 断线时保留最后的快照只读显示，顶部显示 “Disconnected · last updated … · retry in Ns”，所有写操作暂停且不排队。
- 重连时比较 `Health.InstanceID` 与 `DataIdentity`：任一变化都关闭所有浮层并清空其中的草稿（凭据、OAuth、审批、规则删除、工具 / 授权确认、模型配置都以 ID 指向目标，ID 可能在新数据里指向别的对象）、清空就绪度缓存、丢弃所有在途响应和写入完成结果，并在凭据非持久时提醒重新录入。`DataIdentity` 变化时同时清空选择和历史。
- 管理 token 只交给 `apiclient`；网关错误文本若回显 token（包括转义或大小写变化后的形式），整条错误替换为固定文本后才显示。
- 请求超时：读取 6 秒，写入 12 秒，连接检查 / 同步 / Ping 30 秒。

## 6. 包边界与依赖

- `cmd/gatewayctl/tui/` 只经 `internal/apiclient`（窄接口 `GatewayAPI`）和 `internal/apitypes` 访问网关。`.golangci.yml` 的 `gatewayctl-http-contract` 与 [`scripts/check-foundation.py`](../../scripts/check-foundation.py) 共同约束 `cmd/gatewayctl/**`：直接依赖只允许 `apiclient`、`apitypes`、`buildinfo`、`clientconfig`、`clientplugin`、`i18n`、`uitext`、`workspace` 以及 `cmd/gatewayctl` 自己的子包（如共用脱敏规则的 `internal/redact`），传递依赖中不得出现 `gateway`、`store`、`api` 等后端包。
- [`internal/uitext`](../../internal/uitext) 是只依赖标准库的叶子包，桌面端通过别名和薄封装继续使用原有名字。
- 第三方依赖：`bubbletea v1.3.11`、`lipgloss v1.1.1`、`bubbles v1.0.1`（只用 `textinput`、`viewport`、`spinner`、`key`，以及 `textinput` 自带的 `cursor` 设为常亮，避免 SSH 上每 530 ms 重绘）。不引入 `glamour`、`chroma`、`huh`。
- 入口：stdin 或 stdout 不是终端时，在进入备用屏幕之前以状态码 1 退出并给出说明。`q`、`Ctrl+C`、上下文取消和 panic 都会恢复终端。SIGINT / SIGTERM 只有一个处理者：命令在自动主题探测改动 termios 之前就安装信号处理，并以取消上下文的方式结束 Bubble Tea（`tea.WithoutSignalHandler`）；探测期间收到 SIGINT 会先恢复 termios 再退出。OSC 11 探测以非阻塞方式打开终端，写入和等待回复共用 80 ms 期限。
- bubbletea v1 的包初始化会通过 lipgloss 查询终端背景色（termenv 固定 5 秒超时），而 TUI 链接在 `gatewayctl` 里，这会拖慢包括 `list` 在内的每条命令。[`tui/termquiet`](../../cmd/gatewayctl/tui/termquiet/termquiet.go) 依靠 Go 按导入路径排序的初始化顺序抢先把默认渲染器的背景标为已知；Linux 上的 PTY 测试（`cmd/gatewayctl/tui_pty_linux_test.go`）确认启动时没有任何终端查询，`q` 与 `Ctrl+C` 都会退出备用屏幕并恢复光标。

## 7. 测试

`cmd/gatewayctl/tui` 的测试不依赖 PTY：纯视图模型测试（四桶分诊、回合分组、区间合并与压缩、KPI 与脉冲、控制序列剥离），用真实 `apiclient` 对 `httptest` 假网关跑的工作流测试（凭据不回显、两步 OAuth、审批去重与过期、继承复制、乱序响应与实例重启、断线、Traces ↔ Audit 往返），评审回归测试（授权按目标状态保存、私密输入与 token 不进画面、展示脱敏、上游 kind / access 不能注入终端序列、身份变化关闭所有浮层、迟到的写入完成、表单接受顺序、浮层期间的列表读取、跟随游标、窄屏焦点与尺寸提示、剪贴板内容、渲染不改状态），以及在 `80×24`、`100×30`、`140×40`、`119/120` 边界和 `60×16` 下、深色真彩与 `NO_COLOR` 两种模式的逐帧检查：行数不超过高度，每行单元格宽度不超过宽度，只允许 SGR 转义，且夹带控制序列的上游字符串不会泄漏到画面。终端生命周期由 Linux PTY 测试覆盖（`cmd/gatewayctl/tui_pty_linux_test.go`）：启动时无终端查询，`q`、`Ctrl+C` 与 SIGTERM 都恢复终端，主题探测期间的 SIGINT 不会留下关闭回显的 termios。
