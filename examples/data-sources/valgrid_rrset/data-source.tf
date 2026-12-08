data "valgrid_rrset" "www" {
  zone_id = data.valgrid_zone.corp.id
  name    = "www"
  type    = "A"
}
