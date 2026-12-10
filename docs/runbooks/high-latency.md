# High latency (LatencyP99High)

**Signal:** alert `LatencyP99High`; p99 latency above `spec.slo.latencyP99Ms` (default 300 ms).

**Meaning:** the slowest 1% of requests take longer than the target. Errors may be normal.

## Check
1. `query_prometheus` with `latency_p99_seconds`: current p99, in seconds.
2. `get_service_status`: env var names (is `LATENCY_MS` set?), pod count vs HPA desired, CPU limits.
3. `query_prometheus` with `request_rate_by_code`: did traffic jump? The HPA adds pods at 80% CPU, up to 3x replicas.
4. `get_pod_logs`: slow downstream calls, timeouts.

## Fix
Remove the injected delay (`kubectl -n <team> set env deploy/<service> LATENCY_MS-`), roll back a slow release, or raise replicas if the HPA is at its maximum.

## Recovery check
`latency_p99_seconds` below the target for 5 minutes and the alert resolves.
