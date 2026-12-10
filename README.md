# kube-autopilot

A small self-service internal developer platform on Kubernetes. Teams onboard a service with one
`PlatformService` YAML; a Go operator turns it into a hardened Deployment with SLO alerts, and an
MCP server gives an LLM read-only tools for incident triage. Runs locally on kind, free.

| Path          | What                                              | Milestone |
|---------------|---------------------------------------------------|-----------|
| `infra/`      | Terraform: kind cluster + kube-prometheus-stack   | M1 |
| `operator/`   | Go operator (kubebuilder) for `PlatformService`   | M2 |
| `demo/`       | sample HTTP service + chaos scripts               | M3, M5 |
| `mcp-server/` | Go MCP server with read-only triage tools         | M4 |
| `docs/`       | toolchain, runbooks, results                      | all |

Setup: [docs/tools.md](docs/tools.md). Everything runs from WSL2 via `make`.
