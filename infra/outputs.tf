output "kube_context" {
  description = "kubectl context of the cluster (already written to your kubeconfig)."
  value       = module.platform.kube_context
}

output "kubeconfig_path" {
  value = module.platform.kubeconfig_path
}

output "grafana_admin_password" {
  description = "Read with: terraform -chdir=infra output -raw grafana_admin_password"
  value       = module.platform.grafana_admin_password
  sensitive   = true
}

output "grafana_port_forward" {
  description = "Run this, then open http://localhost:3000 (user: admin)."
  value       = "kubectl -n ${var.monitoring_namespace} port-forward svc/kube-prometheus-stack-grafana 3000:80"
}
