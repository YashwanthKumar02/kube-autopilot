# Two-minute demo

**Before the demo** (about 15 minutes, not shown): `make up deploy-operator deploy-demo deploy-mcp`.
Let the load run for 10 minutes so the dashboard has history. Then set up:

1. Terminal A: `kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80`.
2. Terminal B: `make mcp-forward`.
3. Grafana open on "kube-autopilot / Service SLO".
4. Claude Code started in the repo root, with the `kube-autopilot` server enabled (`/mcp`).
5. A third terminal for the commands below.

The error-rate alert takes about 8 minutes to fire, so for a live demo break the service at
the start of the setup, or show `docs/results.md` for the timings.

| Time | Show | Say |
| --- | --- | --- |
| 0:00 | `demo/checkout.yaml` | "This is everything a team writes to get a service on the platform: image, port, team, and an SLO of 99.5% with a 300 ms p99." |
| 0:15 | `kubectl get ps` then `kubectl -n payments get deploy,svc,hpa,networkpolicy,servicemonitor,prometheusrule` | "A Go operator created the team namespace and nine objects in it: Deployment with probes, Service, autoscaler, network policy, ServiceAccount with a Role and binding, scraping and alert rules. The `BUDGET` column is read back from Prometheus." |
| 0:35 | `kubectl -n payments set image deploy/checkout app=nginx`, wait 3 s, `kubectl -n payments get deploy checkout -o wide` | "If someone edits what the operator owns, it puts it back within seconds. That's the reconcile loop." |
| 0:50 | Grafana dashboard | "SLI against the SLO, error budget left, and burn rate with the 6x and 14.4x thresholds the alerts use." |
| 1:00 | `make demo-break SCENARIO=errors` (or the dashboard of an earlier break) | "Half the requests now fail. The burn-rate lines climb; the page fires when both a short and a long window agree, so one bad minute pages nobody." |
| 1:15 | Claude Code: paste the prompt from `docs/triage.md` with "ErrorBudgetBurnFast for checkout" | "Claude triages through an MCP server that can only read: its ServiceAccount can't change anything or read Secrets, and PromQL is limited to templates." |
| 1:40 | Claude's answer: 50% 500s, `ERROR_RATE` env var name (value hidden), runbook fix | "It finds the cause and points at the runbook; a human runs the fix." |
| 1:50 | `make demo-fix SCENARIO=errors`, then `docs/results.md` table | "Four failure types measured: rollout failures detected in about 2 minutes, and three of four never reached users because the rollout stalled." |
| 2:00 | end | |

Afterwards: `make demo-fix SCENARIO=errors` if it wasn't run, and `make down` to free memory.
