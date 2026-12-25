# Agent alerts for production go to the on-call address.
resource "valgrid_alert_channel" "oncall" {
  kind          = "email"
  name          = "On-call"
  email         = "oncall@example.com"
  namespace_ids = [valgrid_namespace.production.id]
}

# Every alert goes to Slack (Pro plan and up).
variable "slack_webhook_url" {
  type      = string
  sensitive = true
}

resource "valgrid_alert_channel" "ops" {
  kind              = "slack"
  name              = "#dns-ops"
  slack_webhook_url = var.slack_webhook_url
}

# Or to Microsoft Teams, through the webhook of a Teams workflow.
variable "teams_webhook_url" {
  type      = string
  sensitive = true
}

resource "valgrid_alert_channel" "noc" {
  kind              = "teams"
  name              = "NOC team"
  teams_webhook_url = var.teams_webhook_url
}

# Or page the on-call team with PagerDuty.
variable "pagerduty_integration_key" {
  type      = string
  sensitive = true
}

resource "valgrid_alert_channel" "pager" {
  kind                      = "pagerduty"
  name                      = "DNS on-call"
  pagerduty_integration_key = var.pagerduty_integration_key
}
