# Readiness probe failing (pods Running but not Ready)

**Signal:** alert `PodsUnavailable`; pods `Running` with `ready=false`; events `Unhealthy: Readiness probe failed`; fewer endpoints behind the Service; PlatformService `Ready=False`.

**Meaning:** the app answers `/readyz` with an error or not at all, so Kubernetes stops sending it traffic. The container is not restarted (only liveness failures restart).

## Check
1. `get_service_status`: which pods are not ready, restart count (should stay flat for readiness-only problems).
2. `get_pod_events`: `Unhealthy` events, with the HTTP status code or timeout in the message.
3. `get_pod_logs`: why the app thinks it isn't ready (dependency down, still warming up, bad config).

## Fix
Fix the cause the app reports (config, dependency). If a release changed the probe path or port, roll back the image.

## Recovery check
All pods `ready=true`; Deployment `available` equals `replicas`.
