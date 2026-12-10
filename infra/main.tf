module "platform" {
  source = "./modules/kind-observability"

  cluster_name                  = var.cluster_name
  node_image                    = var.node_image
  monitoring_namespace          = var.monitoring_namespace
  kube_prometheus_stack_version = var.kube_prometheus_stack_version
  metrics_server_version        = var.metrics_server_version
}
