resource "valgrid_api_token" "ci" {
  description = "Deploy pipeline"
  permissions = ["zone:read", "zone:write"]
  expires_at  = "2027-06-30T00:00:00Z"
}

output "ci_token" {
  value     = valgrid_api_token.ci.credential
  sensitive = true
}
