terraform {
  required_version = ">= 1.6"

  required_providers {
    kind   = { source = "tehcyx/kind", version = "~> 0.13.0" }
    helm   = { source = "hashicorp/helm", version = "~> 3.3" }
    random = { source = "hashicorp/random", version = "~> 3.9" }
  }

  # State is local on purpose: it describes a cluster that only exists on this laptop.
  # See README.md for the S3 backend a team would use.
}
