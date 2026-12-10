# Credentials come from the cluster the module creates, so Terraform creates the
# cluster first and only then installs charts into it.
provider "helm" {
  kubernetes = {
    host                   = module.platform.endpoint
    client_certificate     = module.platform.client_certificate
    client_key             = module.platform.client_key
    cluster_ca_certificate = module.platform.cluster_ca_certificate
  }
}
