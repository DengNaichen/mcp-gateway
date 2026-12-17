# 工具调用遥测

网关通过 OTLP/HTTP 向 OpenTelemetry Collector Contrib 发送 trace。示例配置将调用记录写入 ClickHouse 的 `telemetry.otel_traces`，建表时设置 30 天 TTL。Collector 和数据库在同一台 Linux 主机上，数据库和采集端口监听回环地址。

## 服务端

安装 ClickHouse Server、Client 和 OpenTelemetry Collector Contrib。启动 ClickHouse，创建 `telemetry` 数据库，给专用用户 `mgw_collector` 授予该库的建表和写入权限。将 [collector.yaml](collector.yaml) 放在 `/etc/otelcol-contrib/config.yaml`。通过 Collector 的 systemd EnvironmentFile 设置 `CLICKHOUSE_PASSWORD`，再启动 `otelcol-contrib`。

## 网关端

将本机回环地址的 14318 端口通过 SSH 转发到服务器的 127.0.0.1:4318。在启动网关进程的环境中设置：

```sh
export OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://127.0.0.1:14318/v1/traces
```

设置只在网关进程启动时读取。批处理发送新产生的 span。本地 SQLite 的历史记录保留在本机。

## 查询

在服务端运行 `clickhouse-client --queries-file peak.sql`，按进程统计已收到的上游执行区间重叠峰值，同一纳秒的结束和开始共享边界。见 [peak.sql](peak.sql)。

分析单个回合时，从请求 span 取 `gateway.group` 和 `gateway.group_source`，再用 TraceId 和 ParentSpanId 将上游子 span 关联到请求。宿主回合来源为 `host_turn`，W3C 回退来源为 `traceparent`。没有归组依据时这两个属性缺省。发现请求记录有序的 `gateway.selected_tools`，执行请求在注册表匹配成功后记录 `gateway.tool_id`。上传的数据包含已注册工具的原始 ID，其中可能含有自定义服务名称。Collector 的属性筛选发生在接收之后。

[turn.sql](turn.sql) 按时间列出指定回合的发现候选与实际执行。运行 `clickhouse-client --param_group=<回合键> --queries-file turn.sql`。为对比切分规则，可以在同一份调用记录上重算关联。

## SSH 看板

[看板页面](dashboard/index.html) 展示最近 7 天的并发峰值、发现与调用次数、失败数、工具耗时和最近 100 次请求。[快照查询](dashboard/snapshot.sql) 按 TraceId、SpanId 去重，按网关进程计算并发，再取所有进程的最大值。P95 仅统计已收到的上游执行。实例排除参数用于区分并发演示与日常采集。

页面每 15 秒读取同目录的 `daily.json` 和 `all.json` 中当前选中的快照。服务端定时用只读 ClickHouse 账号执行查询，分别传入演示实例 ID 和空串作为 `excluded_instance`，将结果原子替换为对应的 JSON 文件。浏览器通过 SSH 转发访问回环 HTTP 服务。

近 7 天的安装调用分布按数据目录区分安装。启用 OTLP 后首次生成随机 UUID，保存为 `telemetry-installation-id`。重启复用同一标识，复制整个数据目录也会复制标识。资源属性为 `gateway.installation_id` 和 `os.type`，请求的 `gateway.agent` 来自已验证的宿主信息。看板按安装去重统计 `invoke_tool` 请求（含失败），分组前应用 Agent 和操作系统过滤。缺少安装标识的旧记录单独计数。静态看板快照只包含各区间的安装数。


## 公开诊断入口

Stable 网关默认开启公开诊断。桌面端在「设置 → 通用 → 隐私」可关闭。无界面安装可在网关数据目录创建空文件 `community-telemetry-disabled`。关闭后停止发送新的批次，重新开启需要重启网关。Dev 构建不自动上报。显式配置的 OTLP 环境变量优先。公开导出保留随机安装 ID、进程 ID、系统、受控的客户端类型与结果、span 类型与时序。工具名称、候选工具、宿主回合、输入与输出正文留在本机或用户配置的自托管导出链路。

[公开入口](community-caddy.caddy) 接入 Caddy 的 HTTPS 站点，把公开请求转给仅监听回环地址的 [限流中继](community-ingress.py)。Caddy 覆盖来源 IP 请求头，中继仅将限量的 OTLP Protobuf 请求发送到 [公开采集管道](community-collector.yaml)。公开数据写入 `telemetry.otel_community_traces`，按 30 天保留。公开数据来自未经身份验证的来源，适合观察总体趋势。
