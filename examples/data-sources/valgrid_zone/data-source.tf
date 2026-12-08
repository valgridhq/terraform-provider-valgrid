data "valgrid_zone" "corp" {
  namespace_id = data.valgrid_namespace.default.id
  name         = "corp.internal"
}
