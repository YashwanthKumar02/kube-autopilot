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
  name             = "kube-prometheus-stack"
  repository       = "oci://ghcr.io/prometheus-community/charts" # the https repo's chart downloads timed out here
  chart            = "kube-prometheus-stack"
  version          = var.kube_prometheus_stack_version
  namespace        = var.monitoring_namespace
  create_namespace = true
  values           = [file("${path.module}/kube-prometheus-stack-values.yaml")]
  set_sensitive    = [{ name = "grafana.adminPassword", value = random_password.grafana.result }]
  timeout          = 900 # first install pulls about a dozen images
}
