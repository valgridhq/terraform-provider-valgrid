package provider

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccNamespaceTeamUser(t *testing.T) {
	suffix := acctest.RandString(8)
	config := func(nsDescription, teamEmail, team string) string {
		return fmt.Sprintf(`
resource "valgrid_namespace" "test" {
  name        = "acc-%[1]s"
  description = %[2]q
}

resource "valgrid_team" "test" {
  name  = "Acc %[1]s"
  email = %[3]q
}

data "valgrid_team" "default" {
  name = "default"
}

resource "valgrid_user" "test" {
  first_name = "Ada"
  last_name  = "Lovelace"
  email      = "ada-%[1]s@example.com"
  team_id    = %[4]s
}

data "valgrid_namespace" "by_name" {
  name = upper(valgrid_namespace.test.name)
}

data "valgrid_user" "by_email" {
  email = valgrid_user.test.email
}
`, suffix, nsDescription, teamEmail, team)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config("first", "ops@example.com", "valgrid_team.test.id"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_namespace.test", "description", "first"),
					resource.TestCheckResourceAttrPair("data.valgrid_namespace.by_name", "id", "valgrid_namespace.test", "id"),
					resource.TestCheckResourceAttr("data.valgrid_team.default", "name", "Default"),
					resource.TestCheckResourceAttrPair("valgrid_user.test", "team_id", "valgrid_team.test", "id"),
					resource.TestCheckResourceAttr("valgrid_user.test", "role", "operator"),
					resource.TestCheckResourceAttrPair("data.valgrid_user.by_email", "id", "valgrid_user.test", "id"),
				),
			},
			{
				// Clearing values and moving the user are in-place updates.
				Config: config("", "", "data.valgrid_team.default.id"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("valgrid_namespace.test", plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction("valgrid_user.test", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_namespace.test", "description", ""),
					resource.TestCheckResourceAttr("valgrid_team.test", "email", ""),
					resource.TestCheckResourceAttrPair("valgrid_user.test", "team_id", "data.valgrid_team.default", "id"),
				),
			},
			{ResourceName: "valgrid_namespace.test", ImportState: true, ImportStateVerify: true},
			{ResourceName: "valgrid_team.test", ImportState: true, ImportStateVerify: true},
			{ResourceName: "valgrid_user.test", ImportState: true, ImportStateVerify: true},
		},
	})
}

func TestAccZoneAndRRSets(t *testing.T) {
	zone := fmt.Sprintf("acc-%s.internal", acctest.RandStringFromCharSet(8, acctest.CharSetAlpha))
	config := func(zoneName, wwwRecords string, ttl int) string {
		return fmt.Sprintf(`
data "valgrid_namespace" "default" {
  name = "Default"
}

resource "valgrid_zone" "test" {
  namespace_id = data.valgrid_namespace.default.id
  name         = %[1]q
  description  = "acceptance test"
  soa = {
    ttl        = 900
    hostmaster = "dns_admin.%[4]s"
  }
}

resource "valgrid_rrset" "www" {
  zone_id = valgrid_zone.test.id
  name    = "WWW"
  type    = "AAAA"
  ttl     = %[3]d
  records = %[2]s
}

resource "valgrid_rrset" "mx" {
  zone_id = valgrid_zone.test.id
  type    = "MX"
  records = ["10 mail", "20   Backup.%[4]s."]
}

resource "valgrid_rrset" "txt" {
  zone_id = valgrid_zone.test.id
  name    = "_acme-challenge"
  type    = "TXT"
  records = ["token one", "token two"]
}

data "valgrid_zone" "by_name" {
  namespace_id = data.valgrid_namespace.default.id
  name         = valgrid_zone.test.name
}

data "valgrid_rrset" "www" {
  zone_id = valgrid_zone.test.id
  name    = "www"
  type    = "AAAA"
  depends_on = [valgrid_rrset.www]
}
`, zoneName, wwwRecords, ttl, zone)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config(zone, `["2001:DB8::1", "2001:db8:0::2"]`, 300),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_zone.test", "soa.ttl", "900"),
					resource.TestCheckResourceAttr("valgrid_zone.test", "soa.primary_ns", "ns1."+zone),
					resource.TestCheckResourceAttr("valgrid_rrset.mx", "name", "@"),
					resource.TestCheckResourceAttr("valgrid_rrset.www", "ttl", "300"),
					resource.TestCheckTypeSetElemAttr("valgrid_rrset.www", "records.*", "2001:DB8::1"),
					resource.TestCheckTypeSetElemAttr("data.valgrid_rrset.www", "records.*", "2001:db8::1"),
					resource.TestCheckTypeSetElemAttr("data.valgrid_rrset.www", "records.*", "2001:db8::2"),
					resource.TestCheckResourceAttrPair("data.valgrid_zone.by_name", "id", "valgrid_zone.test", "id"),
				),
			},
			{
				// A respelled zone name or record plans no change.
				Config: config(strings.ToUpper(zone)+".", `["2001:db8::1", "2001:DB8::2"]`, 300),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				}},
			},
			{
				Config: config(zone, `["2001:db8::1", "2001:db8::3"]`, 60),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("valgrid_rrset.www", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_rrset.www", "ttl", "60"),
					resource.TestCheckTypeSetElemAttr("valgrid_rrset.www", "records.*", "2001:db8::3"),
					resource.TestCheckResourceAttr("valgrid_rrset.www", "records.#", "2"),
				),
			},
			{ResourceName: "valgrid_zone.test", ImportState: true, ImportStateVerify: true},
			{
				ResourceName:      "valgrid_rrset.txt",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources["valgrid_zone.test"].Primary.ID + "/_acme-challenge/txt", nil
				},
			},
			{
				ResourceName:      "valgrid_rrset.www",
				ImportState:       true,
				ImportStateVerify: true,
				// Imported names and records are in the API's spelling.
				ImportStateVerifyIgnore: []string{"name"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					r := s.RootModule().Resources["valgrid_rrset.www"].Primary
					return r.Attributes["zone_id"] + "/" + r.ID, nil
				},
			},
		},
	})
}

func TestAccRRSetValidation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: `
resource "valgrid_rrset" "bad" {
  zone_id = "01938f6e-0000-7000-8000-000000000000"
  name    = "www"
  type    = "A"
  records = ["10.0.0.1", "2001:db8::1"]
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`not a valid A record`),
			},
			{
				Config: `
resource "valgrid_rrset" "bad" {
  zone_id = "01938f6e-0000-7000-8000-000000000000"
  name    = "www"
  type    = "CNAME"
  records = ["a", "b"]
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Too many CNAME records`),
			},
			{
				Config: `
resource "valgrid_rrset" "bad" {
  zone_id = "01938f6e-0000-7000-8000-000000000000"
  name    = "www.corp.internal."
  type    = "A"
  records = ["10.0.0.1"]
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid name`),
			},
		},
	})
}

func TestAccAgentAndAPIToken(t *testing.T) {
	suffix := acctest.RandString(8)
	config := func(agentName, description, permissions string) string {
		return fmt.Sprintf(`
resource "valgrid_namespace" "test" {
  name = "acc-agents-%[1]s"
}

resource "valgrid_agent" "test" {
  namespace_id = valgrid_namespace.test.id
  name         = %[2]q
}

resource "valgrid_api_token" "test" {
  description = %[3]q
  permissions = %[4]s
}
`, suffix, agentName, description, permissions)
	}
	var agentCredential, tokenID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config("dc1", "ci", `["zone:read"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("valgrid_agent.test", "credential", regexp.MustCompile(`^vga_`)),
					resource.TestMatchResourceAttr("valgrid_api_token.test", "credential", regexp.MustCompile(`.{20,}`)),
					resource.TestCheckResourceAttrSet("valgrid_api_token.test", "expires_at"),
					resource.TestCheckResourceAttrSet("valgrid_api_token.test", "user_id"),
					func(s *terraform.State) error {
						agentCredential = s.RootModule().Resources["valgrid_agent.test"].Primary.Attributes["credential"]
						tokenID = s.RootModule().Resources["valgrid_api_token.test"].Primary.ID
						return nil
					},
				),
			},
			{
				// Renaming keeps the credential; new permissions make a new token.
				Config: config("dc1-bind", "ci job", `["zone:read", "zone:write"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("valgrid_agent.test", plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction("valgrid_api_token.test", plancheck.ResourceActionDestroyBeforeCreate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					func(s *terraform.State) error {
						if got := s.RootModule().Resources["valgrid_agent.test"].Primary.Attributes["credential"]; got != agentCredential {
							return fmt.Errorf("agent credential changed on rename")
						}
						if s.RootModule().Resources["valgrid_api_token.test"].Primary.ID == tokenID {
							return fmt.Errorf("token was not replaced")
						}
						return nil
					},
				),
			},
			{
				Config: config("dc1-bind", "deploys", `["zone:write", "zone:read"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("valgrid_api_token.test", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr("valgrid_api_token.test", "description", "deploys"),
			},
			{ResourceName: "valgrid_agent.test", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"credential"}},
			{ResourceName: "valgrid_api_token.test", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"credential"}},
		},
	})
}
