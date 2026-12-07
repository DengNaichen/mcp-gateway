# 工具路由策略

网关默认在进程内执行 BM25F。收到发现请求后，网关先按 `services`、身份、仓库授权与策略规则过滤候选工具。工具名或 ID 精确匹配时优先。其余结果须匹配意图中的能力对象，单独命中服务名或通用动作词不足以选中工具。工具名及描述开头同时覆盖动作和对象时排在其他 BM25F 命中之前，使一次发现可以同时召回查找和执行工具。候选不超过 `max_tools` 时，已有命中、仅对已知服务发出宽泛请求，或意图缺少可识别的通用动作词时可以补齐小目录。显式动作缺少可信对象匹配时返回 `no_match`。

显式设置 `GATEWAY_ROUTING=hierarchical,bm25,refine` 可启用 Decisions 方案 A：先按服务限定范围，大候选集先经 BM25F 召回，再由 Decisions 逐工具打分并精选。策略实现在 [`core/routing/strategy.go`](../../core/routing/strategy.go) 与 [`core/routing/discovery.go`](../../core/routing/discovery.go)（摘要与 `routing.Client` 接口见 [`capabilities.go`](../../core/routing/capabilities.go) 和 [`types.go`](../../core/routing/types.go)），OpenAI、Gemini 与 SystemOne 的 Decisions 和 Choice 协议调用在 [`core/modelclient/`](../../core/modelclient)（`decisions.go`、`decisions_gemini.go`、`decisions_systemone.go`、`choice.go`），门面串联、授权过滤与路由选项在 [`core/discovery.go`](../../core/discovery.go) 与 [`internal/gateway/routing_strategy.go`](../../internal/gateway/routing_strategy.go)。系统整体架构见 [系统架构总览](architecture.md)，端到端时序与追踪边界见 [MCP 调用链路与追踪边界](call-flow-and-tracing.md)，实验过程记录在 [`evals/routing/NOTES.md`](../../evals/routing/NOTES.md)，本文只写结论与当前机制。

## 1. Decisions 路由的设计背景

网关只向 Agent 暴露 `discover_tools` 和 `invoke_tool` 两个 MCP 工具。`discover_tools` 收到一句自然语言意图，从所有已授权工具（历史评测库存为 14 个服务、391 个只读工具）里挑出一小组需要的工具，直接返回完整定义与 `input_schema`。挑选由 Decisions 模型完成：它不生成文本，只对给定输入回答一组问题，每题返回概率。

主要约束：

- 意图常是中文，工具描述多为英文。调用方宜用简短英文关键词或短语描述能力，目标工具为中文描述时可直接用中文。
- Decisions 的是非题彼此独立，一道题看不见另一道题，表达不了「从这几个里选一个」。
- 输入 token 按分钟限速，成本随候选数线性增长（约 0.2k token/工具）。
- 分数对输入格式敏感，固定阈值不可靠。

评测目标为精度达到 95% 以上，同时召回不下降。

## 2. 三步策略

### 第一步：按服务收窄（`hierarchical`）

输入一个 JSON：`{intent, context, services:[{id, name, description, tools:[工具名...]}]}`，意图放在最前。每个服务一道是非题：「服务 X 是否提供直接服务于当前任务的工具（含必要的标识符查找）？按它的描述和工具名判断。」

规则：概率达到 0.5 的服务进入下一步，按概率排序最多取 3 个；都不够 0.5 时取最高的一个，交由下一步判断。候选只有一个服务时跳过；请求带 `services` 参数时也跳过，直接限定在指定服务内。

效果：单次请求的候选数由最大的服务决定，而不是所有工具之和。在 83 道正例里未丢过正确服务。开销随服务数增长（14 个服务约 6k token），与工具总数无关。

### 服务筛选后的 BM25F 召回（方案 A，`bm25`）

[BM25 召回器](../../core/routing/bm25.go) 在本地处理已授权且已按服务限定的候选。候选数超过 **30** 时，最多取 **30** 个正分工具送入第二步；30 个及以下直接进入 Decisions，例如 GitHub 的 28 个工具全部保留。

| 匹配字段 | 权重 |
| --- | ---: |
| 工具名和工具 ID | 3.0 |
| 标签 | 2.0 |
| 服务 ID | 1.5 |
| 描述 | 1.0 |
| 输入 schema 属性名 | 0.35 |

排序器对描述使用 Okapi BM25 长度归一化（`k1=1.2`、`b=0.75`），并对名称、标签、服务 ID 和 schema 属性名叠加按 IDF 加权的字段加分。意图与工具名或 ID 完全相同时优先，意图包含完整本地工具名的所有词时加分，其余按分数降序、ID 升序排列。分词支持标识符拆词（同时保留 `GitHub`、`PostgreSQL` 等驼峰或帕斯卡专有名词的拼接词形）、英文 Snowball（Porter2）词干归一，以及中日韩文字的单字和相邻双字。上下文只取前 512 个字符，独有词权重为 0.3；背景词过多时整体降权，且仅上下文命中不会压制回退。

排序器最多读取两层、64 个不同的 `properties` 属性名，并解析本地 `$defs` 与 `definitions` 引用（不遍历 `items`、`allOf`、`anyOf`、`oneOf`）。默认只有 BM25 使用这些名字。旧实验把参数名放进模型摘要后，共用 `projectId` 等参数的工具也被判为相关，精度从 81% 降至 71%。Decisions 的是非题和精选题仍使用原有摘要，只有显式开启旧选项 `params` 才会加入顶层参数名。

若跨语言或同义表达导致意图无区分性词法命中（包括零命中、仅命中所有候选共有的服务名如「列出我所有的 Vercel 项目」、仅上下文命中，或超过 Top-K 个候选在最高分完全平局），网关将本轮全部候选交给 Decisions。`routing.bm25` Span 记录召回前后的数量（`gateway.candidates`、`gateway.selected`）、配置的 `gateway.bm25_top_k` 与 `gateway.bm25_fallback`。回退时该标志为 `true`，两个数量相等。

### 第二步：逐工具是非题

输入 `{intent, context, candidates:[{id, server_id, name, description, tags, read_only}]}`，用结构体序列化保证意图在候选之前（map 按键排序会把意图挤到几千 token 之后，一个工具的分数曾因此从 0.93 掉到 0.46）。每个工具一道题，题里直接用工具 ID 点名，不用 `candidates[i]`（序号在 151 个工具时模型数不准，精度仅 29%）。规则文本在每道题里重复，省略后会掉 8 到 12 个百分点。

概率达到 0.5 的过线，按概率排序，最多取 8 个进入第三步。

### 第三步：精选（`refine`）

过线候选再问一道 choice 题：「哪一个候选最直接完成当前任务？」选项是每个候选的 ID 和描述首行，外加 `none`。模型返回整个概率分布。

返回规则：

1. 胜出的工具一定返回；其他候选占比不低于胜者一半的也一并返回。两个同样直接的工具（如 `count_pageviews` 和 `aggregate_pageviews`）会同时返回；相邻但次要的工具（如 `get_project_trace` 对 `get_runtime_errors`，24% 对 55%）会被过滤。
2. `none` 胜出时，回看第二步：若有候选相关性达到 0.9，忽略 `none`，仍按分布返回。choice 题只能单选，任务需要两个工具或几个服务各有一个同样对的工具时，模型常会答 `none`。
3. 否则，若过线候选来自多个服务，返回 `needs_context`，并在 `question` 里列出这些服务，提示用 `services` 参数指定。
4. 否则返回 `no_match`。

效果：Vercel 单服务 151 个工具的精度从 81% 提升到 100%，召回不变。多一次调用，输入约 300 到 2,000 token。

## 3. 历史基线数据

下表为 2026-11-14 的历史基线：14 个服务、391 个工具，配置为 `hierarchical,refine`，每组运行一次。方案 A（加 `bm25` 召回）尚无对应的在线精度、召回率或 token 测量。

| 评测 | 召回 | 精度 | no_match | token/次 |
| --- | --- | --- | --- | --- |
| `multi.json`（61 题） | 55/55 | 100% | 6/6 | 15,485 |
| `github.json`（20 题） | 16/17 | 100% | 3/3 | 13,662 |
| `vercel.json`（24 题） | 21/21 | 100% | 3/3 | 39,377 |

对照：同样 352 个工具平铺路由加精选，92,810 token/次，精度 98%。

4 道召回失败都是意图在多个服务间同样成立（「我是谁」「我的团队」「v1.2.0 的发布说明」在 GitHub、Vercel、Sentry、Linear 之间），网关返回 `needs_context`，评测将其标为可接受。

## 4. 试过并否决的方案

- 仅靠关键词检索处理所有模型场景：中文意图对不上英文描述时会漏选。方案 A 把词法检索用于缩减大候选集，零命中时交由 Decisions 处理。
- 把参数名加进候选摘要：精度从 81% 降到 71%。`projectId`、`teamId` 这类公共参数让查找类工具也显得相关。排序器读属性名是为了匹配查询词，是非题却把它当成相关性证据。
- 调高固定阈值：噪声工具概率 53% 到 86%，正确工具 71% 到 99%，两者重叠，不存在单一阈值可以分开。
- 按名字前缀在服务内再分组：Vercel 分出 68 组、其中 43 组只有一个工具，噪声工具和正确工具大多不在同一组。
- 规则只在上下文写一次：省 26% 到 30% token，精度掉 8 到 12 个百分点。

## 5. 接口与开关

- 请求参数：`intent`、`context`、可选 `services`（服务 ID 列表，限定范围并跳过第一步）。
- 响应字段：`status` 为 `selected`、`needs_context` 或 `no_match`；`servers` 为第一步选中的服务；每个工具的 `reason` 写明相关性概率与精选占比；`prompt_tokens` 为各阶段之和。
- 环境变量 `GATEWAY_ROUTING`：为空或 `local` 时使用进程内 BM25F。显式列出阶段名可按需组合：`hierarchical,bm25,refine` 启用方案 A，`hierarchical,refine` 可做关闭 BM25 的 A/B 对照，`bm25` 仅在逐工具判断前做召回，`flat` 仅做逐工具判断。

## 6. 已知限制

- 阈值（0.5 过线、占比不低于胜者一半、0.9 覆盖线）定自上述 105 道题，题目是读过工具列表后编写的，未在未见意图上验证。每种配置只跑过一次。
- 目前只测过 `gemini-decision-1`。OpenAI 的 Decisions 接口单次 100 题上限未验证；若接口不返回 choice 概率分布，第三步退化为只返回胜者。
- BM25 有命中时，默认最多发送 30 道工具题。零命中回退或关闭 BM25 时，大服务（如 Vercel 151 个工具）仍可能超过单次题数上限；部分命中也可能漏掉仅在语义上相关的工具。
- 服务数继续增长时第一步开销线性上升；几十个服务以上需要在服务层之上再分一层，或改用向量召回。
- 「包含标识符查找」这条规则会把 `list_projects` 带进来，精选压住了它，但规则本身未改动。
- 历史基线中新接的 11 个服务使用占位凭据导入，只能路由不能执行；Figma 未授权。

## 7. 与 pi 的对应关系

| pi | MCP Gateway |
| --- | --- |
| 系统提示里列 MCP 服务器一行摘要，脚本可读服务器工具名 | 第一步的服务摘要 |
| `tool_search` 用 BM25 取 8 个，主模型从中挑 | 大候选集先召回最多 30 个，Decisions 逐个判断后最多取 8 个交给 choice 题 |
| 排序器读 schema 属性名 | BM25 低权重使用，默认模型摘要省略 |
| 工具变更以补丁追加以保住缓存 | 不适用，每次 discover 独立 |

SDK 宿主可以将 core/modelclient.New 返回的无状态客户端传给路由器；密钥回调按操作读取，HTTP 连接由宿主指定的 Transport 管理。
