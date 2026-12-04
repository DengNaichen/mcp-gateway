-- Per gateway process, across the retained upstream spans.
WITH intervals AS
(
    SELECT DISTINCT ResourceAttributes['service.instance.id'] AS instance,
           TraceId, SpanId, toUnixTimestamp64Nano(Timestamp) AS start_ns,
           start_ns + toInt64(Duration) AS end_ns
    FROM telemetry.otel_traces
    WHERE ServiceName = 'mcp-gateway' AND SpanName = 'upstream.call' AND Duration > 0
), changes AS
(
    SELECT instance, edge.1 AS ts, sum(edge.2) AS delta
    FROM intervals
    ARRAY JOIN [(start_ns, 1), (end_ns, -1)] AS edge
    GROUP BY instance, ts
), counts AS
(
    SELECT instance, sum(delta) OVER (PARTITION BY instance ORDER BY ts) AS active
    FROM changes
)
SELECT instance, max(active) AS peak_upstream_calls
FROM counts GROUP BY instance ORDER BY peak_upstream_calls DESC
