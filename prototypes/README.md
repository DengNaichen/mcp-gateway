# Prototypes

存放 MCP Gateway 控制面的 UI / 交互原型与设计规范文档。所有文档与链接使用仓库内相对路径；完整设计与交付流程见 [.agents/skills/prototype/SKILL.md](../.agents/skills/prototype/SKILL.md)。

- 启动本地预览：`python3 .agents/skills/prototype/scripts/serve-prototype.py --open`
- 校验原型与链接：`python3 .agents/skills/prototype/scripts/verify-prototype.py`（从仓库根目录运行）

## 索引

| 名称 | 入口文件 | 状态 | 说明 |
| --- | --- | --- | --- |
| Stripe 新版配色对比 | [stripe-refresh.html](stripe-refresh/stripe-refresh.html) | 已实现 | 在「上游服务」示例画面上并排对比当前 Sail 配色与新版 Stripe 颜色和阴影（`#533afd` 强调色、深海军蓝文字、`rgba(0,55,112)` 阴影），字号、圆角和组件形状不变，支持并排 / 单列切换与浅深色主题；规范见 [stripe_refresh_design.md](stripe-refresh/stripe_refresh_design.md) |
| 控件阴影对比 | [elevation.html](control-elevation/elevation.html) | 已实现 | 调整前 / 轻微浮起并排对比，覆盖导航、按钮和卡片，支持同步切换导航与浅深色主题；规范见 [elevation_design.md](control-elevation/elevation_design.md) |
| Control Plane 极简重构原型 | [control-plane-prototype.html](control-plane/control-plane-prototype.html) | 迭代中（v0.1.0 + 服务就绪度闭环 + 零信任 M1 增量） | 全 9 页（概览 / 上游服务 / MCP 市场 / 工具目录 / 仓库绑定 / 连接客户端 / 请求日志 / 路由沙盒 / 访问与路由）可点击高保真原型，含「概览」纯运行时信号与 15 分钟脉冲条、「上游服务」三层就绪度状态解耦与列表分诊（需处理优先分组排序、状态筛选、行内就地修复动作、启用开关 / 凭据与实时连接就绪度 / 历史检查追溯、缺失凭据首屏告警与一键钥匙串补齐复测）、MCP 市场卡片与安装配置弹窗、「连接客户端」（六端官方插件一键安装、琥珀橙更新按钮、旧版全局 MCP 自动迁移、校验 Prompt 复制、Codex 首次信任提示按安装成功记录自动隐藏与降噪 `⋯` 菜单、CLI 命令、自动链接状态与 PATH 提示）、「仓库绑定」（仓库 × MCP 默认授权矩阵、单仓库详情主从双栏、纯仓库维度 `具体仓库 > 全局默认 *` 权限收窄与手动 Hook 片段）、「请求日志」内可切换请求事件与调用追踪（Agent 轮次、步骤时间线、关联请求往返）、真实品牌 SVG 图标、浅/深色双主题及真实超长/混排上游 MCP `description` 清洗排版；零信任能力控制平面增量（M1–M3 基线，不新增一级菜单）：概览「待处理审批」横条、仓库绑定「基线授权矩阵 + 额外限制（Deny / Approve）」、请求日志统一审计账本与行内人机审批、上游服务受控 CLI（`gh`）与 Skill 准入白名单、路由沙盒直接展示命中工具的 Input Schema，支持 `sim_policy` 策略推演；配套设计规范见 [control_plane_design.md](control-plane/control_plane_design.md)（§7） |
| 服务与市场合并原型 | [services-market-merge.html](services-market-merge/services-market-merge.html) | 探索中 | 将「上游服务」与「MCP 市场」合并为单一一级菜单（支持顶部实时切换 `服务` / `外部服务` / `集成` 命名试看），页内以 `已接入` / `市场` 分段切换，含就绪度分诊、行内补齐凭据/测试连接、市场一键添加到已接入闭环及浅/深色主题 |
| 调用追踪与审计日志拆分 | [observability-split.html](observability-split/observability-split.html) | 已实现 | 将「请求日志」拆为「调用追踪」（按 Agent 任务：回合内一次找工具意图及其后续调用，参考 Sentry 的树 + 时间条瀑布图，支持折叠、Agent 思考时间压缩与 A 步骤视图对比）与「审计日志」（一次请求一行、待审批横条、默认隐藏连接握手）两个一级入口，两页互相跳转；规范见 [observability_split_design.md](observability-split/observability_split_design.md) |
| 调用追踪瀑布图精简对比 | [trace-gap-compare.html](trace-gap-compare/trace-gap-compare.html) | 已实现（B） | 用一条真实 Codex 回合左右 / 上下对比瀑布图：A 旧版把「网关外」与子 span 单独成行；B 一请求一行，网关外时间从时间轴拿掉并写成行尾 `+x`，同一轮请求用括号连起，执行条按上游 / 网关自身（≥ 300 ms 变橙）着色；规范见 [observability_split_design.md](observability-split/observability_split_design.md) |
| 仓库绑定矩阵对齐对比 | [repo-matrix-alignment.html](repo-matrix-alignment/repo-matrix-alignment.html) | 已实现 | 对照原生桌面端仓库绑定矩阵视图的表头/复选框错位与右侧「详情」按钮裁切问题，支持切换当前现状、统一居中（推荐）、统一左对齐，含对齐参考线、4/7 服务滚动切换与浅/深色主题 |
| 仓库绑定密度与增删排序 | [repo-matrix-density.html](repo-matrix-density/repo-matrix-density.html) | 已实现（方案 A） | 对比「方案 A：紧凑可定制矩阵」「方案 B：紧凑服务标签行」与「当前现状」，支持拖拽与菜单调整仓库行顺序和服务列顺序、自定义显示/隐藏服务列、行内增删仓库与服务授权（含撤销）、操作列对齐、窄窗冻结首尾列验证及浅/深色主题 |
| 桌面凭据持久化 | [credentials.html](credentials/credentials.html) | 已实现 | 模型与服务凭据的保存、恢复和清除，以及 OAuth 回调反馈；规范见 [credentials_design.md](credentials/credentials_design.md) |
| OAuth 浏览器回调页 | [oauth-callback.html](oauth-callback/oauth-callback.html) | 已实现 | 浏览器完成 OAuth 授权后跳转回 `127.0.0.1/callback` 的落地页，覆盖授权完成 / 授权未完成 / 链接无效三态、服务上下文、内联 Favicon 与浅/深色主题；规范见 [oauth_callback_design.md](oauth-callback/oauth_callback_design.md) |
| 工具更新 | [tool-updates.html](tool-updates/tool-updates.html) | 探索中 | 把「自动维护」包装成「工具更新」，参考 Uber MCP Gateway 的「先审阅再启用」：首次接入与后续更新共用一个审阅页，以 Agent 会读到的描述为核心（AI 改写 / 上游原文 / 自己写，附上一版与 AI 依据的原文），逐工具设为可见或隐藏并给出默认原因，顶部实时显示确认后 Agent 可见与可写数量，主按钮写明结果；概览待处理、侧栏与服务列表提醒，「更新」标签三个开关加高级设置与可撤销记录，浅/深色主题；规范与后端差距见 [tool_updates_design.md](tool-updates/tool_updates_design.md) |
| 设置页 | [settings.html](settings/settings.html) | 已实现 | 侧栏底部「设置」入口与 `⌘,`，四个标签页：模型（路由模型配置列表、单选设为当前、编辑弹窗含掩码密钥与测试连接、钥匙串不可用与空状态）、通用（主题、语言、登录时启动）、网关（MCP 地址、监听地址、数据目录，只读）、关于（版本、渠道、检查更新、诊断信息）；原型控制可切换 Dev / Stable、钥匙串状态、超长名称与测试结果，浅/深色主题；规范与实现差距见 [settings_design.md](settings/settings_design.md) |
| mgw 终端控制面 | [cli_tui_design.md](cli-tui/cli_tui_design.md) | 已实现 | SSH 场景下的 `mgw tui`：七个一级视图（概览 / 上游服务 / 工具 / 仓库授权 / 调用追踪 / 审计 / 模型）、Sail 自适应配色与不阻塞的主题判定、三层输入路由、掩码凭据与两步无头 OAuth、审批倒计时与冲突对账、调用追踪 ↔ 审计往返跳转、包边界与无 PTY 测试；无 HTML 原型，界面以真实终端渲染为准 |
| 服务与详情极简重构 | [service-detail.html](service-detail/service-detail.html) | 定稿（待实现） | 移除一级「工具目录」菜单，将工作台收敛为 4 项正交导航（概览 / 服务 / 仓库绑定 / 连接客户端），通过「服务」列表页统一搜索与全局 `⌘K` 承接跨服务工具检索；「服务」页采用单行 `服务 [ 已接入 \| 市场 ]` 分段页头（市场去掉冗余「已接入」筛选、绿点状态误导与卡片名称复读，保留正交的 `全部 / 云端 SaaS / 本地工具` 与自定义接入）；「服务详情」收敛为紧凑单行页头 + 2 Tab（工具 / 配置），异常态改为顶部内联告警条 + 一键修复，工具列表采用「写操作 / 只读」独立分组容器（写操作区带暖琥珀外框与顶栏，零行内黄色胶囊，全部关闭后自动退色）+ 正交筛选（`全部 / 写操作 / 只读` + 启用状态 + 按命中排序）+ 行内命中次数 + 批量操作菜单（含撤销），右侧滑出抽屉集成描述覆写、完整 ID 复制、Input Schema 与沙盒测试，支持 4 种状态场景与浅/深色主题 |
