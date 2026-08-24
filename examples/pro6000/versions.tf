terraform {
  required_version = ">= 1.5.0"

  required_providers {
    autodl = {
      source  = "fuergaosi233/autodl"
      version = "~> 0.1"
    }
  }
}

provider "autodl" {
  # Reads AUTODL_TOKEN. Do not put the developer token in this file.
  operation_timeout_seconds = 1800
  poll_interval_seconds     = 5
}
