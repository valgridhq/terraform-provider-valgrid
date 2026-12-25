# The payroll page must answer, seen from every agent of the namespace.
resource "valgrid_check" "payroll" {
  namespace_id = valgrid_namespace.production.id
  name         = "Payroll"
  hostname     = "payroll.${valgrid_zone.corp.name}"
  kind         = "https"
  path         = "/healthz"
}

# The database must accept connections, checked every 5 minutes by one agent.
resource "valgrid_check" "database" {
  namespace_id     = valgrid_namespace.production.id
  name             = "Orders database"
  hostname         = "orders-db.${valgrid_zone.corp.name}"
  kind             = "tcp"
  port             = 5432
  interval_seconds = 300
  agent_ids        = [valgrid_agent.dns1.id]
}

# The name must have an address.
resource "valgrid_check" "ldap" {
  namespace_id = valgrid_namespace.production.id
  name         = "Directory"
  hostname     = "ldap.${valgrid_zone.corp.name}"
  kind         = "dns"
}

# While every address of the website fails, the name answers with the backup.
resource "valgrid_check" "website" {
  namespace_id = valgrid_namespace.production.id
  name         = "Website"
  hostname     = "www.${valgrid_zone.corp.name}"
  kind         = "https"

  failover = {
    mode           = "backup"
    backup_address = "10.30.4.17"
    switch_back    = "after_15_minutes"
  }

  depends_on = [valgrid_rrset.www]
}
