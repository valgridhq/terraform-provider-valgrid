terraform {
  required_providers {
    valgrid = {
      source  = "valgridhq/valgrid"
      version = "~> 0.5"
    }
  }
}

# Reads the API token from VALGRID_API_KEY.
provider "valgrid" {}
