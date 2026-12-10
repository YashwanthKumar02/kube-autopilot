# infra: kind cluster + observability (Terraform)

`make up` creates a local kind cluster and installs kube-prometheus-stack (Prometheus, Grafana,
Alertmanager, Prometheus Operator) into it. `make down` destroys both.

```
infra/
├── versions.tf    Terraform + provider version pins
├── providers.tf   helm provider, wired to the cluster's credentials
├── main.tf        calls the module
├── variables.tf   inputs with defaults
├── outputs.tf     context, Grafana password, port-forward command
└── modules/kind-observability/   reusable "cluster + observability" module
    ├── main.tf                    kind_cluster, random_password, helm_release
    ├── kube-prometheus-stack-values.yaml
    ├── variables.tf / outputs.tf / versions.tf
```

## Use

```bash
make up
terraform -chdir=infra output -raw grafana_admin_password; echo
$(terraform -chdir=infra output -raw grafana_port_forward)   # then http://localhost:3000, user admin
make down
```

| Variable | Default | Meaning |
|---|---|---|
| `cluster_name` | `kube-autopilot` | kind cluster name; context is `kind-<name>` |
| `node_image` | `null` (provider default) | `kindest/node:<tag>`, picks the Kubernetes version |
| `monitoring_namespace` | `monitoring` | where the chart is installed |
| `kube_prometheus_stack_version` | `95.0.0` | pinned chart version |

Override with `-var`, e.g. `terraform -chdir=infra apply -var cluster_name=dev`.

## State

State is local (`infra/terraform.tfstate`, git-ignored) because it describes a cluster that
only exists on this laptop. A team sharing real infrastructure keeps state remotely, so everyone
plans against the same record and two applies can't run at once:

```hcl
terraform {
  backend "s3" {
    bucket       = "my-org-tfstate"
    key          = "kube-autopilot/terraform.tfstate"
    region       = "ap-south-1"
    encrypt      = true
    use_lockfile = true # S3-native state lock (Terraform >= 1.10); older setups used a DynamoDB table
  }
}
```

State can contain secrets (here: the Grafana password, the cluster's client key), so the bucket
must be private, encrypted and versioned.

## Optional AWS variant (documented, not built)

Only the module changes. Swap `modules/kind-observability`'s `kind_cluster` for an EKS cluster
(`terraform-aws-modules/vpc/aws` + `terraform-aws-modules/eks/aws`), and point the helm
provider at it with the `aws_eks_cluster` / `aws_eks_cluster_auth` data sources. The
`helm_release` and its values stay the same. Cost warning: the EKS control plane alone is billed
hourly (roughly $0.10/hour), plus nodes and NAT gateways, so this project never requires it.
