# Triage transcript: readiness

Alerts firing: PodsUnavailable. Captured 2026-12-10T22:27:55Z through the kube-autopilot MCP server.

## list_platform_services {}

```text
checkout team=payments image=kube-autopilot-demo-app:dev ready=False degraded=False(Healthy) budget=100.0%
```

## get_service_status {"service": "checkout"}

```text
PlatformService checkout (namespace payments)
spec: map[image:kube-autopilot-demo-app:dev port:8080 replicas:2 resources:map[limits:map[memory:128Mi] requests:map[cpu:50m memory:64Mi]] slo:map[availabilityTarget:99.5 latencyP99Ms:300] team:payments]
errorBudgetRemaining: 100.0%
condition Ready=False reason=PodsNotReady: 2/2 pods available
condition Degraded=False reason=Healthy: 2/2 pods available
deployment: replicas=3 updated=1 ready=2 available=2 unavailable=1
container app image=kube-autopilot-demo-app:dev limits=[memory=128Mi] env names=[FAIL_READINESS] (values hidden)
pod checkout-57599459cf-rvd5n phase=Running
  container app ready=false restarts=0
pod checkout-76d75d4474-bdlw5 phase=Running
  container app ready=true restarts=0
pod checkout-76d75d4474-p6ntr phase=Running
  container app ready=true restarts=0
hpa: current=2 desired=2 min=2 max=6
```

## get_pod_events {"service": "checkout"}

```text
2026-12-10T21:35:00Z Normal Pod/checkout-76d75d4474-bdlw5 Scheduled x1: Successfully assigned payments/checkout-76d75d4474-bdlw5 to kube-autopilot-control-plane
2026-12-10T21:35:00Z Normal Pod/checkout-76d75d4474-bdlw5 Pulled x1: Container image "kube-autopilot-demo-app:dev" already present on machine and can be accessed by the pod
2026-12-10T21:35:00Z Normal Pod/checkout-76d75d4474-bdlw5 Created x1: Container created
2026-12-10T21:35:00Z Normal Pod/checkout-76d75d4474-bdlw5 Started x1: Container started
2026-12-10T21:35:00Z Warning Pod/checkout-76d75d4474-bdlw5 Unhealthy x1: Readiness probe failed: Get "http://10.244.0.17:8080/readyz": dial tcp 10.244.0.17:8080: connect: connection refused
2026-12-10T21:35:00Z Normal ReplicaSet/checkout-76d75d4474 SuccessfulCreate x1: Created pod: checkout-76d75d4474-bdlw5
2026-12-10T21:35:00Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled up replica set checkout-76d75d4474 from 0 to 1
2026-12-10T21:35:01Z Normal ReplicaSet/checkout-5d6dc5cd56 SuccessfulDelete x1: Deleted pod: checkout-5d6dc5cd56-wkg48
2026-12-10T21:35:01Z Normal Pod/checkout-76d75d4474-p6ntr Scheduled x1: Successfully assigned payments/checkout-76d75d4474-p6ntr to kube-autopilot-control-plane
2026-12-10T21:35:01Z Normal Pod/checkout-76d75d4474-p6ntr Pulled x1: Container image "kube-autopilot-demo-app:dev" already present on machine and can be accessed by the pod
2026-12-10T21:35:01Z Normal Pod/checkout-76d75d4474-p6ntr Created x1: Container created
2026-12-10T21:35:01Z Normal Pod/checkout-76d75d4474-p6ntr Started x1: Container started
2026-12-10T21:35:01Z Warning Pod/checkout-76d75d4474-p6ntr Unhealthy x1: Readiness probe failed: Get "http://10.244.0.18:8080/readyz": dial tcp 10.244.0.18:8080: connect: connection refused
2026-12-10T21:35:01Z Normal ReplicaSet/checkout-76d75d4474 SuccessfulCreate x1: Created pod: checkout-76d75d4474-p6ntr
2026-12-10T21:35:01Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled down replica set checkout-5d6dc5cd56 from 2 to 1
2026-12-10T21:35:01Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled up replica set checkout-76d75d4474 from 1 to 2
2026-12-10T21:35:02Z Normal Pod/checkout-5d6dc5cd56-jrfh6 Killing x1: Stopping container app
2026-12-10T21:35:02Z Normal Pod/checkout-5d6dc5cd56-wkg48 Killing x1: Stopping container app
2026-12-10T21:35:02Z Normal ReplicaSet/checkout-5d6dc5cd56 SuccessfulDelete x1: Deleted pod: checkout-5d6dc5cd56-jrfh6
2026-12-10T21:35:02Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled down replica set checkout-5d6dc5cd56 from 1 to 0
2026-12-10T21:35:13Z Warning HorizontalPodAutoscaler/checkout FailedGetResourceMetric x1: failed to get cpu utilization: did not receive metrics for targeted pods (pods might be unready)
2026-12-10T21:35:13Z Warning HorizontalPodAutoscaler/checkout FailedComputeMetricsReplicas x1: invalid metrics (1 invalid out of 1), first error is: failed to get cpu resource metric value: failed to get cpu utilization: did not receive metrics for targeted pods (pods might be unready)
2026-12-10T21:46:10Z Normal Pod/checkout-dbc4b8c74-7kplh Scheduled x1: Successfully assigned payments/checkout-dbc4b8c74-7kplh to kube-autopilot-control-plane
2026-12-10T21:46:10Z Normal ReplicaSet/checkout-dbc4b8c74 SuccessfulCreate x1: Created pod: checkout-dbc4b8c74-7kplh
2026-12-10T21:46:10Z Normal Deployment/checkout ScalingReplicaSet x1: Scaled up replica set checkout-dbc4b8c74 from 0 to 1
2026-12-10T21:47:47Z Normal Pod/checkout-dbc4b8c74-7kplh Pulling x4: Pulling image "kube-autopilot-demo-app:does-not-exist"
2026-12-10T21:47:49Z Warning Pod/checkout-dbc4b8c74-7kplh Failed x4: Failed to pull image "kube-autopilot-demo-app:does-not-exist": failed to pull and unpack image "docker.io/library/kube-autopilot-demo-app:does-not-exist": failed to resolve reference "docker.io/library/kube-autopilot-demo-app:does-not-exist": pull access denied, repository does not exist or may require authorization: server message: insufficient_scope: authorization fai
[truncated by measure.py]
```

## query_prometheus {"service": "checkout", "query": "firing_alerts"}

```text
query: ALERTS{alertstate="firing",namespace="payments"}
evaluated at: 2026-12-10T22:27:55Z
result:
ALERTS{alertname="PodsUnavailable", alertstate="firing", container="kube-state-metrics", deployment="checkout", endpoint="http", instance="10.244.0.7:8080", job="kube-state-metrics", namespace="payments", pod="kube-prometheus-stack-kube-state-metrics-745895c47b-bnqf8", service="checkout", severity="ticket", team="payments"} => 1 @[1796941675.673]
```

## query_prometheus {"service": "checkout", "query": "request_rate_by_code"}

```text
query: sum by (code) (rate(http_requests_total{namespace="payments",service="checkout"}[5m]))
evaluated at: 2026-12-10T22:27:55Z
result:
{code="200"} => 9.491244567617134 @[1796941675.698]
```

## query_prometheus {"service": "checkout", "query": "error_ratio_5m"}

```text
query: autopilot:sli_errors:ratio_rate5m{namespace="payments",service="checkout"}
evaluated at: 2026-12-10T22:27:55Z
result:
autopilot:sli_errors:ratio_rate5m{namespace="payments", service="checkout"} => 0 @[1796941675.711]
```

## query_prometheus {"service": "checkout", "query": "burn_rate_1h"}

```text
query: autopilot:sli_errors:ratio_rate1h{namespace="payments",service="checkout"} / on(namespace, service) (1 - autopilot:slo_target:ratio{namespace="payments",service="checkout"})
evaluated at: 2026-12-10T22:27:55Z
result:
{namespace="payments", service="checkout"} => 0 @[1796941675.725]
```

## query_prometheus {"service": "checkout", "query": "pod_restarts"}

```text
query: kube_pod_container_status_restarts_total{namespace="payments",pod=~"checkout-[a-z0-9]+-[a-z0-9]+"}
evaluated at: 2026-12-10T22:27:55Z
result:
kube_pod_container_status_restarts_total{container="app", endpoint="http", instance="10.244.0.7:8080", job="kube-state-metrics", namespace="payments", pod="checkout-76d75d4474-bdlw5", service="kube-prometheus-stack-kube-state-metrics", uid="20eb0319-76c2-4eb2-9e45-9c2d4dc037e9"} => 0 @[1796941675.738]
kube_pod_container_status_restarts_total{container="app", endpoint="http", instance="10.244.0.7:8080", job="kube-state-metrics", namespace="payments", pod="checkout-76d75d4474-p6ntr", service="kube-prometheus-stack-kube-state-metrics", uid="25c8f63a-e057-4a8f-aa27-318c9e8269c0"} => 0 @[1796941675.738]
kube_pod_container_status_restarts_total{container="app", endpoint="http", instance="10.244.0.7:8080", job="kube-state-metrics", namespace="payments", pod="checkout-57599459cf-rvd5n", service="kube-prometheus-stack-kube-state-metrics", uid="3e235d2e-60bc-4d21-82de-267e7f83d66c"} => 0 @[1796941675.738]
```

## get_pod_logs {"service": "checkout", "pod": "checkout-57599459cf-rvd5n", "tail_lines": 20}

```text
logs of payments/checkout-57599459cf-rvd5n (last 20 lines, max 32 KiB):
2026/12/10 22:25:26 allocating 0 MiB
2026/12/10 22:25:26 listening on :8080, error rate 0.00, added latency 0s, fail readiness true
```

## get_pod_logs {"service": "checkout", "pod": "checkout-76d75d4474-bdlw5", "tail_lines": 20}

```text
logs of payments/checkout-76d75d4474-bdlw5 (last 20 lines, max 32 KiB):
2026/12/10 21:35:00 allocating 0 MiB
2026/12/10 21:35:00 listening on :8080, error rate 0.00, added latency 0s, fail readiness false
```

## get_pod_logs {"service": "checkout", "pod": "checkout-76d75d4474-p6ntr", "tail_lines": 20}

```text
logs of payments/checkout-76d75d4474-p6ntr (last 20 lines, max 32 KiB):
2026/12/10 21:35:01 allocating 0 MiB
2026/12/10 21:35:01 listening on :8080, error rate 0.00, added latency 0s, fail readiness false
```

## search_runbooks {"query": "PodsUnavailable"}

```text
No runbook matched. Available: error-budget-burn.md, high-latency.md, image-pull-failure.md, oomkilled.md, readiness-failure.md
```
