# OOMKilled container (memory limit exceeded)

**Signal:** container `lastTerminated=OOMKilled exitCode=137`; restart count climbing; pods in `CrashLoopBackOff`; alert `ContainerRestarting` (and often `PodsUnavailable`).

**Meaning:** the container used more memory than its limit (`spec.resources.limits.memory` on the PlatformService, default 128Mi), and the kernel killed it.

## Check
1. `get_service_status`: `lastTerminated=OOMKilled`, restart counts, and `limits=` for the container.
2. `query_prometheus` with `pod_restarts`: how fast restarts grow.
3. `get_pod_logs` with `previous=true`: the last lines before the kill (a large allocation, a leak).

## Fix
- If usage is legitimate: raise `spec.resources.limits.memory` on the PlatformService.
- If it is a leak or a bad release: roll back the image.

## Recovery check
Restart count stops increasing for 10+ minutes; pods stay Ready.
