# kube-autopilot

A small internal developer platform on Kubernetes. A team onboards a service with one
14-line `PlatformService` YAML; a Go operator turns it into a Deployment with probes,
autoscaling, a NetworkPolicy, its own ServiceAccount, Prometheus scraping and SLO alerts. A
read-only MCP server lets an LLM (Claude Code) triage incidents from cluster state, logs,
metrics and runbooks. Everything runs locally and free on kind.

```yaml
apiVersion: platform.autopilot.dev/v1alpha1
kind: PlatformService
metadata:
  name: checkout
spec:
  team: payments
  image: kube-autopilot-demo-app:dev
  port: 8080
  replicas: 2
  slo:
    availabilityTarget: "99.5"
    latencyP99Ms: 300
```

## Architecture

```mermaid
flowchart LR
  dev[Team: PlatformService YAML] -->|kubectl apply| api[(Kubernetes API)]
  tf[Terraform] -->|kind + Helm| cluster

  subgraph cluster[kind cluster]
    api
    op[Operator<br/>controller-runtime] -->|watch + reconcile| api
    op -->|creates and owns| kids[Namespace, Deployment, Service, HPA,<br/>NetworkPolicy, ServiceAccount, Role,<br/>ServiceMonitor, PrometheusRule]
    kids --> app[Service pods<br/>/metrics]
    prom[Prometheus<br/>SLO rules + alerts] -->|scrape| app
    op -->|reads error budget| prom
    graf[Grafana<br/>SLO dashboard] --> prom
    mcp[MCP server<br/>read-only ServiceAccount] -->|get / list| api
    mcp -->|allow-listed PromQL| prom
  end

  claude[Claude Code] -->|MCP over HTTP<br/>kubectl port-forward| mcp
```

## Quickstart

Needs Windows 11 + WSL2 Ubuntu + Docker Desktop and the tools in [docs/tools.md](docs/tools.md)
(`bash scripts/check-tools.sh` checks them). From WSL, in the repo root:

```bash
make up                 # kind cluster, kube-prometheus-stack, metrics-server, SLO dashboard (Terraform)
make deploy-operator    # build the operator, install the CRD and controller
make deploy-demo        # build the sample app, onboard it with demo/checkout.yaml, start load
make deploy-mcp         # run the read-only MCP triage server
make demo-break SCENARIO=errors   # then: make demo-fix SCENARIO=errors
```

Measured from an empty machine state on a 15 GB laptop: `make up` 674 s (most of it pulling the
monitoring images), `deploy-operator` 158 s, `deploy-demo` 39 s, `deploy-mcp` 109 s.

Then watch it:

- **Grafana:** `terraform -chdir=infra output -raw grafana_admin_password`, then `kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80` and open http://localhost:3000 (Dashboards > kube-autopilot > Service SLO).
- **Triage with Claude Code:** run `make mcp-forward`, start Claude Code in the repo root (it reads `.mcp.json`), and use the prompt in [docs/triage.md](docs/triage.md).
- **Cleanup:** `make test` runs every check; `make down` removes everything.

## Measured results

Four failures were injected into the demo service with `make demo-break` and timed from
Prometheus' alert history. Details, triage findings and raw data: [docs/results.md](docs/results.md).

| Scenario | Alert | Time to detect | Time to recover | Users affected |
| --- | --- | --- | --- | --- |
| Bad image tag | `PodsUnavailable` | 130 s | 24 s | no: rollout stalled, old pods served |
| Failing readiness probe | `PodsUnavailable` | 145 s | 24 s | no |
| OOMKill | `ContainerRestarting` | 105 s | 268 s | no |
| 50% HTTP 500s | `ErrorBudgetBurnFast` (page) | 495 s | 1,793 s | yes, about 8 minutes |

These are single runs on a laptop, each accurate to about ±30 s (the rule evaluation interval).

## What is where

| Path | What |
| --- | --- |
| `infra/` | Terraform: reusable `kind-observability` module (kind, kube-prometheus-stack, metrics-server, dashboard); charts vendored |
| `operator/` | kubebuilder operator: `PlatformService` CRD, reconciler, SLO rules, envtest suite |
| `demo/` | sample Go service with fault injection, onboarding YAML, load generator |
| `mcp-server/` | Go MCP server: six read-only tools, RBAC, NetworkPolicy, tests |
| `scripts/` | tool check, failure injection (`demo.sh`), measurement (`measure.py`) |
| `docs/` | toolchain, runbooks, triage prompt, results, demo script |

## Design decisions and trade-offs

- **Cluster-scoped CRD, namespace per team.** A `PlatformService` names its team; the operator creates the team namespace and deletes it (through a finalizer) only when the team's last service is gone and the namespace carries the operator's label. Trade-off: creating a PlatformService needs cluster-level rights; per-namespace CRDs would suit self-service RBAC better.
- **The operator owns only the fields it sets.** Updates go through `CreateOrUpdate` with mutate functions that touch the image, ports, probes and resources but never `env` or (after creation) `replicas`. So the HPA can scale and teams can set env vars without the operator fighting them, while drift in owned fields is reverted within seconds.
- **SLOs as code from the spec.** The operator writes a PrometheusRule per service: error-ratio recordings over 8 windows and the Google SRE workbook's multi-window, multi-burn-rate alerts (14.4x and 6x page, 3x and 1x ticket). It reads the remaining budget back into `status`, so `kubectl get ps` shows it. The cost: a 30-day window on a cluster that's hours old says little, as the results show.
- **Two extra pod-health alerts.** The stock kube-prometheus alerts for unavailable or crashing pods wait 15 minutes. Per-service `PodsUnavailable` (2m) and `ContainerRestarting` (1m) detected the three rollout failures in 105 to 145 s. They're tickets, not pages: a stalled rollout didn't hurt users.
- **The MCP server runs in the cluster.** Read-only is enforced by its own ServiceAccount (get/list on six resource types, no Secrets), not by trusting code or the model. PromQL is limited to nine templates filled only with names of services that exist; logs are capped and scoped to the service's pods; env values are never returned; and all output passes a redaction filter. A test calls every tool against fake clients and fails on any write; it was checked against an injected delete.
- **Local first.** kind and vendored Helm charts mean no cloud account. Charts are committed because GitHub-hosted chart downloads and ghcr.io pulls (via Docker's Windows credential helper) failed intermittently from WSL. Upgrading them is a manual `helm pull`. An AWS/EKS variant is documented in `infra/README.md` but not built.

## What I'd do next

1. **Validating admission and defaults per team.** Image allow-lists and resource caps enforced at admission, with a webhook or ValidatingAdmissionPolicy.
2. **Per-namespace RBAC for self-service.** Teams can create PlatformServices only for their own team.
3. **Alert routing.** Alertmanager routes by `team` and `severity` labels to the owning team; today alerts are only visible in Prometheus.
4. **Repeat the measurements.** Several runs per scenario on a cluster with a few days of history, to give TTD/TTR as ranges rather than single values.
5. **Evaluate the triage agent.** Score Claude's triage answers against the known cause of each injected failure, to measure accuracy rather than only collect transcripts.
