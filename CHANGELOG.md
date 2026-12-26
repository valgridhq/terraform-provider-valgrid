# Changelog

## 0.5.0 (2026-12-26)

- The `backup_address` of a `valgrid_check` with failover can be a hostname. The name then answers with a CNAME to it.

## 0.4.0 (2026-12-25)

- New resource `valgrid_check`: agents check from inside your network that an internal name resolves and that what it
  points to answers. Its `failover` changes what the name answers with while the check fails.
- `valgrid_api_token` accepts the `check:read` and `check:write` permissions.

## 0.3.0 (2026-12-25)

- `valgrid_alert_channel` can send alerts to a Microsoft Teams channel: `kind = "teams"` with `teams_webhook_url`.
- `valgrid_alert_channel` can open PagerDuty incidents, closed when the agent recovers: `kind = "pagerduty"` with
  `pagerduty_integration_key`.

## 0.2.2 (2026-12-24)

- TXT records may be written in quotes, as in a zone file: `"\"v=spf1 -all\""` and `"v=spf1 -all"` mean the same.

## 0.2.1 (2026-12-23)

- Fix plans and applies that failed with `RATE_LIMIT_EXCEEDED` on larger configurations. The provider now waits as long
  as the API asks and then continues.

## 0.2.0 (2026-12-22)

- New resource `valgrid_alert_channel`: send agent health alerts to an email address or a Slack channel.
- `valgrid_api_token` accepts the `alert:read` and `alert:write` permissions.
- New resource `valgrid_webhook`: send the organization's events to an HTTPS endpoint as signed webhooks.
- `valgrid_api_token` accepts the `webhook:read`, `webhook:write` and `event:read` permissions.
- `valgrid_api_token` accepts the `sso:read` and `sso:write` permissions.

## 0.1.1 (2026-12-15)

- Add the `shim` package, which the Valgrid Pulumi provider is built from. No change for Terraform users.

## 0.1.0 (2026-12-08)

First release.

- Resources: `valgrid_namespace`, `valgrid_team`, `valgrid_user`, `valgrid_zone`, `valgrid_rrset`, `valgrid_agent`,
  `valgrid_api_token`.
- Data sources: `valgrid_namespace`, `valgrid_team`, `valgrid_user`, `valgrid_zone`, `valgrid_rrset`.
- Import by ID, and RRSets by `<zone_id>/<name>/<type>`.
