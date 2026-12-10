# Triage transcript: errors

Alerts firing: ErrorBudgetBurnFast. Captured 2026-12-10T22:43:26Z through the kube-autopilot MCP server.

## list_platform_services {}

```text
checkout team=payments image=kube-autopilot-demo-app:dev ready=True degraded=True(ErrorBudgetExhausted) budget=-821.2%
```

## get_service_status {"service": "checkout"}

```text
PlatformService checkout (namespace payments)
spec: map[image:kube-autopilot-demo-app:dev port:8080 replicas:2 resources:map[limits:map[memory:128Mi] requests:map[cpu:50m memory:64Mi]] slo:map[availabilityTarget:99.5 latencyP99Ms:300] team:payments]
errorBudgetRemaining: -821.2%
condition Ready=True reason=RolledOut: 2/2 pods available
condition Degraded=True reason=ErrorBudgetExhausted: error budget for the 30d window is spent
deployment: replicas=2 updated=2 ready=2 available=2 unavailable=0
container app image=kube-autopilot-demo-app:dev limits=[memory=128Mi] env names=[ERROR_RATE] (values hidden)
pod checkout-656d5f8d6-vxzc6 phase=Running
  container app ready=true restarts=0
pod checkout-656d5f8d6-wt4ks phase=Running
  container app ready=true restarts=0
hpa: current=2 desired=2 min=2 max=6
```

## get_pod_events {"service": "checkout"}

```text
[earlier lines cut by measure.py]
ckout-699546979c-f854r Pulled x5: Container image "kube-autopilot-demo-app:dev" already present on machine and can be accessed by the pod
2026-12-10T22:30:00Z Normal Pod/checkout-699546979c-f854r Created x5: Container created
2026-12-10T22:30:00Z Normal Pod/checkout-699546979c-f854r Started x5: Container started
2026-12-10T22:30:00Z Warning Pod/checkout-699546979c-f854r Unhealthy x6: Readiness probe failed: Get "http://10.244.0.25:8080/readyz": dial tcp 10.244.0.25:8080: connect: connection refused
2026-12-10T22:30:07Z Warning Pod/checkout-699546979c-f854r BackOff x12: Back-off restarting failed container app in pod checkout-699546979c-f854r_payments(d44717ff-01c1-4e2f-a0be-4d1be941292b)
2026-12-10T22:30:23Z Normal ReplicaSet/checkout-699546979c SuccessfulDelete x1: Deleted pod: checkout-699546979c-f854r
2026-12-10T22:30:23Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled down replica set checkout-699546979c from 1 to 0
2026-12-10T22:35:05Z Normal Pod/checkout-656d5f8d6-vxzc6 Scheduled x1: Successfully assigned payments/checkout-656d5f8d6-vxzc6 to kube-autopilot-control-plane
2026-12-10T22:35:05Z Normal ReplicaSet/checkout-656d5f8d6 SuccessfulCreate x1: Created pod: checkout-656d5f8d6-vxzc6
2026-12-10T22:35:05Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled up replica set checkout-656d5f8d6 from 0 to 1
2026-12-10T22:35:06Z Normal Pod/checkout-656d5f8d6-vxzc6 Pulled x1: Container image "kube-autopilot-demo-app:dev" already present on machine and can be accessed by the pod
2026-12-10T22:35:06Z Normal Pod/checkout-656d5f8d6-vxzc6 Created x1: Container created
2026-12-10T22:35:06Z Normal Pod/checkout-656d5f8d6-vxzc6 Started x1: Container started
2026-12-10T22:35:06Z Warning Pod/checkout-656d5f8d6-vxzc6 Unhealthy x1: Readiness probe failed: Get "http://10.244.0.26:8080/readyz": dial tcp 10.244.0.26:8080: connect: connection refused
2026-12-10T22:35:06Z Normal Pod/checkout-656d5f8d6-wt4ks Scheduled x1: Successfully assigned payments/checkout-656d5f8d6-wt4ks to kube-autopilot-control-plane
2026-12-10T22:35:06Z Normal ReplicaSet/checkout-656d5f8d6 SuccessfulCreate x1: Created pod: checkout-656d5f8d6-wt4ks
2026-12-10T22:35:06Z Normal Pod/checkout-76d75d4474-bdlw5 Killing x1: Stopping container app
2026-12-10T22:35:06Z Normal ReplicaSet/checkout-76d75d4474 SuccessfulDelete x1: Deleted pod: checkout-76d75d4474-bdlw5
2026-12-10T22:35:06Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled down replica set checkout-76d75d4474 from 2 to 1
2026-12-10T22:35:06Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled up replica set checkout-656d5f8d6 from 1 to 2
2026-12-10T22:35:07Z Normal Pod/checkout-656d5f8d6-wt4ks Pulled x1: Container image "kube-autopilot-demo-app:dev" already present on machine and can be accessed by the pod
2026-12-10T22:35:07Z Normal Pod/checkout-656d5f8d6-wt4ks Created x1: Container created
2026-12-10T22:35:07Z Normal Pod/checkout-656d5f8d6-wt4ks Started x1: Container started
2026-12-10T22:35:07Z Warning Pod/checkout-656d5f8d6-wt4ks Unhealthy x1: Readiness probe failed: Get "http://10.244.0.27:8080/readyz": dial tcp 10.244.0.27:8080: connect: connection refused
2026-12-10T22:35:07Z Normal Pod/checkout-76d75d4474-p6ntr Killing x1: Stopping container app
2026-12-10T22:35:07Z Normal ReplicaSet/checkout-76d75d4474 SuccessfulDelete x1: Deleted pod: checkout-76d75d4474-p6ntr
2026-12-10T22:35:07Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled down replica set checkout-76d75d4474 from 1 to 0
2026-12-10T22:35:22Z Warning HorizontalPodAutoscaler/checkout FailedGetResourceMetric x2: failed to get cpu utilization: unable to get metrics for resource cpu: no metrics returned from resource metrics API
2026-12-10T22:35:22Z Warning HorizontalPodAutoscaler/checkout FailedComputeMetricsReplicas x2: invalid metrics (1 invalid out of 1), first error is: failed to get cpu resource metric value: failed to get cpu utilization: unable to get metrics for resource cpu: no metrics returned from resource metrics API
```

## query_prometheus {"service": "checkout", "query": "firing_alerts"}

```text
query: ALERTS{alertstate="firing",namespace="payments"}
evaluated at: 2026-12-10T22:43:26Z
result:
ALERTS{alertname="ErrorBudgetBurnFast", alertstate="firing", namespace="payments", service="checkout", severity="page", team="payments"} => 1 @[1796942606.369]
```

## query_prometheus {"service": "checkout", "query": "request_rate_by_code"}

```text
query: sum by (code) (rate(http_requests_total{namespace="payments",service="checkout"}[5m]))
evaluated at: 2026-12-10T22:43:26Z
result:
{code="200"} => 4.771929824561402 @[1796942606.397]
{code="500"} => 4.768421052631579 @[1796942606.397]
```

## query_prometheus {"service": "checkout", "query": "error_ratio_5m"}

```text
query: autopilot:sli_errors:ratio_rate5m{namespace="payments",service="checkout"}
evaluated at: 2026-12-10T22:43:26Z
result:
autopilot:sli_errors:ratio_rate5m{namespace="payments", service="checkout"} => 0.49779086892488955 @[1796942606.415]
```

## query_prometheus {"service": "checkout", "query": "burn_rate_1h"}

```text
query: autopilot:sli_errors:ratio_rate1h{namespace="payments",service="checkout"} / on(namespace, service) (1 - autopilot:slo_target:ratio{namespace="payments",service="checkout"})
evaluated at: 2026-12-10T22:43:26Z
result:
{namespace="payments", service="checkout"} => 10.40908533581735 @[1796942606.432]
```

## query_prometheus {"service": "checkout", "query": "pod_restarts"}

```text
query: kube_pod_container_status_restarts_total{namespace="payments",pod=~"checkout-[a-z0-9]+-[a-z0-9]+"}
evaluated at: 2026-12-10T22:43:26Z
result:
kube_pod_container_status_restarts_total{container="app", endpoint="http", instance="10.244.0.7:8080", job="kube-state-metrics", namespace="payments", pod="checkout-656d5f8d6-wt4ks", service="kube-prometheus-stack-kube-state-metrics", uid="7aa133c3-c2a9-4dfc-a381-b13f3effca8a"} => 0 @[1796942606.447]
kube_pod_container_status_restarts_total{container="app", endpoint="http", instance="10.244.0.7:8080", job="kube-state-metrics", namespace="payments", pod="checkout-656d5f8d6-vxzc6", service="kube-prometheus-stack-kube-state-metrics", uid="5ecb0b11-d185-4dd5-b7c4-c48e3d9151aa"} => 0 @[1796942606.447]
```

## get_pod_logs {"service": "checkout", "pod": "checkout-656d5f8d6-vxzc6", "tail_lines": 20}

```text
logs of payments/checkout-656d5f8d6-vxzc6 (last 20 lines, max 32 KiB):
2026/12/10 22:35:06 allocating 0 MiB
2026/12/10 22:35:06 listening on :8080, error rate 0.50, added latency 0s, fail readiness false
```

## get_pod_logs {"service": "checkout", "pod": "checkout-656d5f8d6-wt4ks", "tail_lines": 20}

```text
logs of payments/checkout-656d5f8d6-wt4ks (last 20 lines, max 32 KiB):
2026/12/10 22:35:07 allocating 0 MiB
2026/12/10 22:35:07 listening on :8080, error rate 0.50, added latency 0s, fail readiness false
```

## search_runbooks {"query": "ErrorBudgetBurnFast"}

```text
=== error-budget-burn.md (score 2) ===
# Error budget burn (ErrorBudgetBurnFast / ErrorBudgetBurnSlow)

**Signal:** alert `ErrorBudgetBurnFast` (page) or `ErrorBudgetBurnSlow` (ticket); PlatformService condition `Degraded` with reason `ErrorBudgetExhausted`; HTTP 5xx errors rising.

**Meaning:** the share of failed requests is high enough to spend the 30-day error budget early. Burn rate 14.4 spends 2% of the budget in 1 hour; 6 spends 5% in 6 hours.

## Check
1. `query_prometheus` with `request_rate_by_code`: how many 500s vs 200s per second.
2. `query_prometheus` with `burn_rate_1h` and `burn_rate_6h`: still burning, or already over?
3. `get_service_status`: did the image or env var names change recently? Are all pods Ready?
4. `get_pod_logs`: look for error lines or stack traces around the start of the burn.
5. `get_pod_events`: a recent rollout (ScalingReplicaSet) right before the burn points to a bad release.

## Likely causes
- A bad release: errors start with a rollout. Fix: roll back the image.
- Fault injection or bad config: env var `ERROR_RATE` set on the Deployment. Fix: `kubectl -n <team> set env deploy/<service> ERROR_RATE-`.
- A failing dependency: errors in logs name a downstream host.

## Recovery check
`error_ratio_5m` back under `1 - target` (0.005 for 99.5%), then `burn_rate_1h` falling.
```
