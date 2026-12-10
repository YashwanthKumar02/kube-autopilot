variable "cluster_name" {
  description = "Name of the kind cluster."
  type        = string
  default     = "kube-autopilot"

  validation {
    condition     = can(regex("^[a-z0-9]([-a-z0-9]*[a-z0-9])?$", var.cluster_name))
    error_message = "cluster_name must be lowercase letters, digits and dashes (a DNS label)."
  }
}

variable "node_image" {
  description = "kindest/node image, which sets the Kubernetes version. null = the provider's default."
  type        = string
  default     = null
}

variable "monitoring_namespace" {
  description = "Namespace for Prometheus, Grafana and Alertmanager."
  type        = string
  default     = "monitoring"
}

variable "kube_prometheus_stack_version" {
  description = "Pinned kube-prometheus-stack chart version."
  type        = string
  default     = "95.0.0"
}

variable "metrics_server_version" {
  description = "Pinned metrics-server chart version."
  type        = string
  default     = "3.14.0"
}
