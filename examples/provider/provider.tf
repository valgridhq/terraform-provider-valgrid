terraform {
  required_providers {
    valgrid = {
      source  = "valgridhq/valgrid"
      version = "~> 0.2"
    }
  }
}

# Reads the API token from VALGRID_API_KEY.
provider "valgrid" {}
