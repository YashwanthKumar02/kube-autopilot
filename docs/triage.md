# AI-assisted triage with the MCP server

The MCP server gives Claude Code six read-only tools over the cluster. It runs as a pod with
its own ServiceAccount that can only `get` and `list` PlatformServices, pods, pod logs, events,
Deployments and HPAs. It can't read Secrets, can't change anything, and hides env var values.

## Connect

```bash
make deploy-mcp     # once per code change
make mcp-forward    # keep this terminal open
```

Start Claude Code in the repo root. It reads `.mcp.json` and asks once whether to enable the
`kube-autopilot` server. Check with `/mcp`.

| Tool | What it returns |
| --- | --- |
| `list_platform_services` | every service with team, image, Ready, Degraded reason, budget |
| `get_service_status` | spec, conditions, Deployment counts, pods with restarts and waiting/terminated reasons, HPA, env var names |
| `get_pod_events` | the last 50 events for the service's Deployment, ReplicaSets, pods and HPA |
| `get_pod_logs` | up to 500 lines / 32 KiB of one pod's logs, `previous` for the crashed container |
| `query_prometheus` | one of nine templates: `error_ratio_5m`, `error_ratio_1h`, `burn_rate_1h`, `burn_rate_6h`, `error_budget_remaining`, `latency_p99_seconds`, `request_rate_by_code`, `firing_alerts`, `pod_restarts` |
| `search_runbooks` | the two best-matching files in `docs/runbooks` |

## Triage prompt

Paste this, replacing the first line:

```text
Alert: <alert name or symptom, e.g. "ErrorBudgetBurnFast for checkout">.

Triage it with the kube-autopilot MCP tools only. Read-only: do not run kubectl or change anything.
1. list_platform_services, then get_service_status for the affected service.
2. Gather evidence: get_pod_events, query_prometheus (request_rate_by_code, error_ratio_5m,
   burn_rate_1h, latency_p99_seconds, pod_restarts as relevant), get_pod_logs if pods are
   crashing or erroring (previous=true after a restart).
3. search_runbooks with the symptom words you found.
Then answer in this format:
- Impact: who is affected and how badly (numbers from Prometheus, with timestamps).
- Most likely cause: one sentence, and the evidence for it.
- Ruled out: what you checked that looks healthy.
- Fix: the exact command or spec change from the runbook, for a human to run.
- Verify: the query or status that shows recovery.
Say "unknown" rather than guess when evidence is missing.
```
