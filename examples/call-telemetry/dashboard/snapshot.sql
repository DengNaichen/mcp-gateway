WITH spans AS (
    SELECT DISTINCT TraceId, SpanId, ParentSpanId, SpanName, Timestamp, Duration,
           ResourceAttributes['service.instance.id'] AS instance,
           SpanAttributes['gen_ai.tool.name'] AS tool,
           SpanAttributes['gateway.tool_id'] AS requested_tool,
           SpanAttributes['gateway.outcome'] AS outcome,
           SpanAttributes['gateway.group'] AS turn,
           SpanAttributes['gateway.selected_tools'] AS candidates
    FROM telemetry.otel_traces
    WHERE ServiceName = 'mcp-gateway' AND Timestamp >= now() - INTERVAL 7 DAY
      AND instance != {excluded_instance:String}
), edges AS (
    SELECT instance, edge.1 AS ts, sum(edge.2) AS delta FROM spans
    ARRAY JOIN [(toUnixTimestamp64Nano(Timestamp), 1),
                (toUnixTimestamp64Nano(Timestamp) + toInt64(Duration), -1)] AS edge
    WHERE SpanName = 'upstream.call' AND Duration > 0 GROUP BY instance, ts
), active AS (
    SELECT sum(delta) OVER (PARTITION BY instance ORDER BY ts) AS n FROM edges
), tools AS (
    SELECT tool, count() AS calls, round(quantileExact(0.95)(Duration) / 1e6) AS p95
    FROM spans WHERE SpanName = 'upstream.call' GROUP BY tool ORDER BY calls DESC, tool LIMIT 30
), recent AS (
    SELECT formatDateTime(r.Timestamp,'%m-%d %H:%i:%S','Asia/Shanghai') AS time,
           r.SpanName AS op, coalesce(nullIf(r.requested_tool,''), child.tool,'') AS target,
           r.outcome AS result, round(r.Duration / 1e6) AS ms, r.turn AS grp, r.candidates AS choices
    FROM spans AS r LEFT ANY JOIN (SELECT * FROM spans WHERE SpanName='upstream.call') AS child
        ON child.TraceId=r.TraceId AND child.ParentSpanId=r.SpanId
    WHERE r.SpanName IN ('discover_tools','invoke_tool') ORDER BY r.Timestamp DESC LIMIT 100
)
SELECT formatDateTime(now(),'%F %T','Asia/Shanghai') AS updated,
       countIf(SpanName='invoke_tool') AS invokes,
       countIf(SpanName='invoke_tool' AND outcome='error') AS errors,
       countIf(SpanName='discover_tools') AS discoveries,
       countIf(SpanName IN ('invoke_tool','discover_tools') AND turn!='') AS grouped,
       (SELECT max(n) FROM active) AS peak,
       (SELECT groupArray(tuple(tool,calls,p95)) FROM tools) AS tools,
       (SELECT groupArray(tuple(time,op,target,result,ms,grp,choices)) FROM recent) AS recent
FROM spans FORMAT JSONEachRow
