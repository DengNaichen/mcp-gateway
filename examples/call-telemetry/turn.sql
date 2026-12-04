-- Show discoveries and invocations for a single host turn, in request order.
-- clickhouse-client --param_group=<group> --queries-file turn.sql
SELECT Timestamp, SpanName, SpanAttributes['gateway.selected_tools'] AS candidates,
       SpanAttributes['gateway.tool_id'] AS invoked_tool,
       SpanAttributes['gateway.outcome'] AS outcome, Duration / 1e6 AS duration_ms
FROM telemetry.otel_traces
WHERE ServiceName = 'mcp-gateway'
  AND SpanName IN ('discover_tools', 'invoke_tool')
  AND SpanAttributes['gateway.group'] = {group:String}
  AND {group:String} != ''
ORDER BY Timestamp, SpanId
