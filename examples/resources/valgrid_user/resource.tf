resource "valgrid_user" "ada" {
  first_name = "Ada"
  last_name  = "Lovelace"
  email      = "ada@example.com"
  team_id    = valgrid_team.network.id
  role       = "owner"
}
