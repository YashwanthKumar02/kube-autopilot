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
