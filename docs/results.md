# Failure scenarios: measured results

Four failures were injected into the `checkout` demo service on a fresh local kind cluster
(`make down && make up`, then the operator, demo app and MCP server deployed) on 2026-12-10,
with about 9.5 requests/second of steady load. Every number below comes from Prometheus or
Kubernetes records; raw data is in `docs/results/measurements.jsonl` and the triage
transcripts in `docs/results/<scenario>-triage.md`.

## Summary

| Scenario | Injected with | Alert that fired | TTD | Fix | TTR |
| --- | --- | --- | --- | --- | --- |
| Bad image tag | `make demo-break SCENARIO=bad-image` | `PodsUnavailable` (ticket) | **130 s** | image back to `:dev` on the PlatformService | **24 s** |
| Failing readiness probe | `SCENARIO=readiness` | `PodsUnavailable` (ticket) | **145 s** | remove `FAIL_READINESS` | **24 s** |
| OOMKill (200 MiB vs 128 Mi limit) | `SCENARIO=oom` | `ContainerRestarting` (ticket) | **105 s** | remove `ALLOC_MB` | **268 s** |
| 50% HTTP 500s | `SCENARIO=errors` | `ErrorBudgetBurnFast` (page), later `ErrorBudgetBurnSlow` (ticket) | **495 s** | remove `ERROR_RATE` | **1,793 s** (page alert) |

- **TTD** (time to detect) = first Prometheus evaluation with the alert *firing* minus the time of the break.
- **TTR** (time to recover) = first evaluation with the alert no longer firing minus the time of the fix.
- Alert history was read back from Prometheus' `ALERTS` series at a 5 s step. Rules are evaluated every 30 s, so each figure is accurate to about ±30 s.

## How it was measured

`scripts/measure.py <scenario>` waits until no `checkout` alert is pending or firing, records the
time, runs `make demo-break`, polls until an alert fires, runs the triage tool sequence through the
MCP server (saved verbatim), runs `make demo-fix`, waits for the alerts to resolve, then reads the
timeline back from Prometheus.

The triage transcripts were collected by that script through the read-only MCP server, following
the order in `docs/triage.md`. The findings below are Claude's reading of those transcripts, written
as the triage agent would answer.

## Scenario details

### 1. Bad image tag

- **Alert:** `PodsUnavailable` at 21:48:20Z, 130 s after the PlatformService image was changed to `kube-autopilot-demo-app:does-not-exist` at 21:46:10Z. The detection time is mostly the alert's `for: 2m`.
- **Triage findings:**
  - `get_service_status`: new pod `checkout-dbc4b8c74-7kplh` is `Pending`, `waiting=ImagePullBackOff`, "failed to resolve reference docker.io/library/kube-autopilot-demo-app:does-not-exist". The two old pods are Running and ready. The Deployment shows `replicas=3 updated=1 available=2 unavailable=1`.
  - `query_prometheus`: 9.5 requests/s, all 200; 5-minute error ratio 0. **Users were not affected**: the rolling update keeps old pods serving until a new one is ready.
  - PlatformService: `Ready=False (PodsNotReady)`, `Degraded=False`.
  - Cause: the image tag does not exist.
- **Fix:** set `spec.image` back on the PlatformService (`make demo-fix SCENARIO=bad-image`). The operator owns the Deployment's image, so the fix goes on the PlatformService, not the Deployment.
- **Recovery:** the alert resolved 24 s after the fix.

### 2. Failing readiness probe

- **Alert:** `PodsUnavailable` at 22:27:49Z, 145 s after `FAIL_READINESS=true` was set at 22:25:24Z.
- **Triage findings:**
  - `get_service_status`: new pod `checkout-57599459cf-rvd5n` is Running with `ready=false` and `restarts=0`. A readiness failure doesn't restart the container, unlike a liveness failure. The Deployment shows `unavailable=1`; the old pods still serve.
  - `get_pod_logs`: the new pod logs `fail readiness true`.
  - Events: "Readiness probe failed: HTTP probe failed with statuscode: 503" (x17 for this pod). These events were cut from this scenario's transcript by the script's 4,000-character limit, which kept the oldest events at the time. They appear in the oom transcript, captured three minutes later, and the script now keeps the newest events.
  - Traffic: 9.5 requests/s, all 200, so no user impact.
  - Cause: the app reports itself not ready.
- **Fix:** remove `FAIL_READINESS`.
- **Recovery:** 24 s.

### 3. OOMKill

- **Alert:** `ContainerRestarting` at 22:30:21Z, 105 s after `ALLOC_MB=200` was set at 22:28:36Z. `PodsUnavailable` would also have fired, but the fix came first.
- **Triage findings:**
  - `get_service_status`: pod `checkout-699546979c-f854r` shows `restarts=4`, `waiting=CrashLoopBackOff (back-off 1m20s)` and `lastTerminated=OOMKilled exitCode=137`. The container limit is `memory=128Mi`.
  - `get_pod_logs` with `previous=true`: the crashed container's last line is `allocating 200 MiB`, with no "listening" line after it, so it died during startup allocation.
  - Old pods are healthy; error ratio 0, so no user impact.
  - Cause: the process needs more memory than its limit.
- **Fix:** remove `ALLOC_MB`. Raising `spec.resources.limits.memory` would be the fix if the usage were legitimate.
- **Recovery: 268 s.** Slower than the others because the alert is `increase(restarts[5m]) > 1`: the restarts must age out of the 5-minute window before it clears. A faster reset would need a different signal (for example "currently in CrashLoopBackOff"). That's a trade-off between flapping and reset speed.

### 4. Error-rate injection

- **Alert:** `ErrorBudgetBurnFast` (severity page) at 22:43:20Z, 495 s after `ERROR_RATE=0.5` took effect at 22:35:05Z. `ErrorBudgetBurnSlow` (ticket) followed at 22:53:20Z.
- **Why 8 minutes:** the 5-minute error ratio jumps to 0.5 almost at once, but the page also needs a *long* window to agree: the 1h ratio above 14.4 × 0.005 = 0.072, or the 6h ratio above 6 × 0.005 = 0.03. The cluster had about an hour of clean traffic, so 50% errors needed several minutes to lift a long-window average over its threshold; then the alert waits its `for: 2m`. Which of the two pairs crossed first wasn't recorded. This is the multi-window design working: one bad minute doesn't page anyone.
- **Triage findings:**
  - `query_prometheus`: 4.77 requests/s of 500s vs 4.77/s of 200s; 5-minute error ratio 0.498; 1h burn rate 10.4.
  - `get_service_status`: all pods Ready (so not a crash), `Degraded=True (ErrorBudgetExhausted)`, env var names now include `ERROR_RATE` (value hidden by the server).
  - `get_pod_logs`: `error rate 0.50`.
  - `search_runbooks`: returned `error-budget-burn.md`, whose fix line names `ERROR_RATE`.
  - Cause: injected error rate from a config change. **This is the only scenario with user impact**: half of all requests failed for about 8 minutes.
- **Fix:** remove `ERROR_RATE` (22:43:27Z). The 5-minute error ratio returned to 0 within minutes.
- **Recovery: 1,793 s for the page alert.** The page has two conditions: 1h and 5m above 14.4x, OR 6h and 30m above 6x. The second pair stays true until the error minutes leave the 30-minute window. `ErrorBudgetBurnSlow` (3x over 1d and 2h) was still firing when measurement ended, as it should be: about 1,800 errors were a real dent in the budget, and a ticket to review it is the right outcome.
- **Measurement note:** the host machine ran low on memory and stopped `measure.py` while it waited for this alert to resolve. The break and fix times come from the Deployment's ReplicaSet scale-up events. Detection and resolution come from Prometheus' `ALERTS` history, the same source the script uses.

## What the runs showed

1. **Rolling updates turned three of four failures into non-events for users.** Bad image, failing readiness and OOMKill all stalled the rollout while the old pods kept serving: 0 errors at about 9.5 requests/s. Only the error-rate injection, where the new pods became Ready and took traffic, hurt users.
2. **The operator's status told these apart.** Rollout failures gave `Ready=False` with `Degraded=False`; the error injection gave `Ready=True` with `Degraded=True (ErrorBudgetExhausted)`.
3. **The stock alerts would have been much slower.** kube-prometheus-stack's `KubePodNotReady` and `KubeDeploymentReplicasMismatch` wait 15 minutes. The operator's per-service `PodsUnavailable` (`for: 2m`) and `ContainerRestarting` (`for: 1m`) detected in 105 to 145 s.
4. **Runbook search by alert name failed for three of four alerts.** The runbooks didn't mention the two new alert names, so `search_runbooks` returned "No runbook matched" for `PodsUnavailable` and `ContainerRestarting`. Fixed after the runs: the runbooks now name their alerts, and a test checks that every alert the operator creates finds a runbook. The MCP image needs `make deploy-mcp` to include the updated runbooks.

## Reproduce

```bash
make down && make up && make deploy-operator deploy-demo deploy-mcp
kubectl -n monitoring port-forward svc/kube-prometheus-stack-prometheus 9090:9090 &
kubectl -n kube-autopilot-mcp port-forward svc/mcp-server 8090:80 &
sleep 600   # let clean traffic build up first
for s in bad-image readiness oom errors; do python3 scripts/measure.py $s; done
```

Expect about an hour in total, most of it the error-rate scenario. The run needs enough free memory
for the cluster: on this 15 GB laptop, the host stopped background jobs twice when memory got low.
