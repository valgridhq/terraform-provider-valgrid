# A records for www.corp.internal.
resource "valgrid_rrset" "www" {
  zone_id = valgrid_zone.corp.id
  name    = "www"
  type    = "A"
  ttl     = 300
  records = ["10.0.0.10", "10.0.0.11"]
}

# MX records at the zone apex (name defaults to "@").
resource "valgrid_rrset" "mail" {
  zone_id = valgrid_zone.corp.id
  type    = "MX"
  records = ["10 mail1", "20 mail2.corp.internal."]
}

# One RRSet per host from a map.
locals {
  hosts = {
    db1 = "10.0.1.21"
    db2 = "10.0.1.22"
  }
}

resource "valgrid_rrset" "hosts" {
  for_each = local.hosts
  zone_id  = valgrid_zone.corp.id
  name     = each.key
  type     = "A"
  records  = [each.value]
}
