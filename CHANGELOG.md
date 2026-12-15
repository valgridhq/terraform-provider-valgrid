# Changelog

## 0.1.1 (unreleased)

- Add the `shim` package, which the Valgrid Pulumi provider is built from. No change for Terraform users.

## 0.1.0 (2026-12-08)

First release.

- Resources: `valgrid_namespace`, `valgrid_team`, `valgrid_user`, `valgrid_zone`, `valgrid_rrset`, `valgrid_agent`,
  `valgrid_api_token`.
- Data sources: `valgrid_namespace`, `valgrid_team`, `valgrid_user`, `valgrid_zone`, `valgrid_rrset`.
- Import by ID, and RRSets by `<zone_id>/<name>/<type>`.
