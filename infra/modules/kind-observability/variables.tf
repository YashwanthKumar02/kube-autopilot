variable "cluster_name" {
  description = "Name of the kind cluster; the kube context becomes kind-<name>."
  type        = string
}

variable "node_image" {
  description = "kindest/node image (sets the Kubernetes version). null = the provider's default."
  type        = string
  default     = null
}

variable "monitoring_namespace" {
  description = "Namespace for kube-prometheus-stack."
  type        = string
}

variable "kube_prometheus_stack_version" {
  description = "Helm chart version of kube-prometheus-stack."
  type        = string
}

variable "metrics_server_version" {
  description = "Helm chart version of metrics-server."
  type        = string
}
