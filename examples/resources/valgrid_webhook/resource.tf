# Agent health changes go to an incident bot (Pro plan and up).
resource "valgrid_webhook" "incidents" {
  url         = "https://hooks.example.com/valgrid"
  description = "Incident bot"
  event_types = ["agent.health_changed"]
}

# Every zone and record change in production goes to CI.
resource "valgrid_webhook" "ci" {
  url           = "https://ci.example.com/hooks/dns"
  event_types   = ["zone.*", "rrset.*", "config.published"]
  namespace_ids = [valgrid_namespace.production.id]
}

# The receiver verifies events with this secret.
output "incidents_webhook_secret" {
  value     = valgrid_webhook.incidents.secret
  sensitive = true
}
