resource "valgrid_zone" "corp" {
  namespace_id = valgrid_namespace.production.id
  name         = "corp.internal"
  description  = "Office and server names"

  # Optional; fields left out keep Valgrid's defaults.
  soa = {
    hostmaster = "dns-admin.corp.internal"
    ttl        = 3600
  }
}
