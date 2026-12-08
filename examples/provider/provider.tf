terraform {
  required_providers {
    valgrid = {
      source  = "valgridhq/valgrid"
      version = "~> 0.1"
    }
  }
}

# Reads the API token from VALGRID_API_KEY.
provider "valgrid" {}
