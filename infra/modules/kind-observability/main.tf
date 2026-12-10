resource "kind_cluster" "this" {
  name           = var.cluster_name
  node_image     = var.node_image
  wait_for_ready = true
}

# Generated, so no password is ever written in code; read it with `terraform output`.
resource "random_password" "grafana" {
  length  = 24
  special = false
}

resource "helm_release" "kube_prometheus_stack" {
  name = "kube-prometheus-stack"
  # Vendored (996 KB): the https repo's downloads timed out, and pulling from ghcr.io makes Helm
  # call Docker's Windows credential helper, which failed intermittently from WSL even on
  # `destroy`. Fetched with `helm pull oci://ghcr.io/prometheus-community/charts/kube-prometheus-stack`,
  # sha256 c2fa36858aa8293a78658c43182de6f31a07b62f4298ee637a28e56b95529d60 (95.0.0).
  chart            = "${path.module}/charts/kube-prometheus-stack-${var.kube_prometheus_stack_version}.tgz"
  namespace        = var.monitoring_namespace
  create_namespace = true
  values = [
    file("${path.module}/kube-prometheus-stack-values.yaml"),
    # Grafana loads the SLO dashboard from this JSON file at startup.
    yamlencode({ grafana = {
      dashboardProviders = { "dashboardproviders.yaml" = { apiVersion = 1, providers = [{
        name    = "kube-autopilot", folder = "kube-autopilot", type = "file",
        options = { path = "/var/lib/grafana/dashboards/kube-autopilot" }
      }] } }
      dashboards = { kube-autopilot = { slo = { json = file("${path.module}/dashboards/slo.json") } } }
    } }),
  ]
  set_sensitive = [{ name = "grafana.adminPassword", value = random_password.grafana.result }]
  timeout       = 900 # first install pulls about a dozen images
}

# Supplies the CPU usage the HorizontalPodAutoscaler scales on; kind has none by default.
resource "helm_release" "metrics_server" {
  name = "metrics-server"
  # Vendored: downloads of this chart from GitHub release storage kept timing out, and the
  # project publishes no OCI copy. Fetched with `helm pull metrics-server/metrics-server`,
  # sha256 c2ca1185c01e6e7f53dd1b7d131f0c9b3fa50e003ed068b784563a1b5a3422a1 (3.14.0).
  chart     = "${path.module}/charts/metrics-server-${var.metrics_server_version}.tgz"
  namespace = "kube-system"
  # kind's kubelets use self-signed serving certificates.
  values = [yamlencode({ args = ["--kubelet-insecure-tls"] })]
}
