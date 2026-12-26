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

func TestAccAlertChannels(t *testing.T) {
	suffix := acctest.RandString(8)
	config := func(emailName, namespaces string, slackEnabled bool) string {
		return fmt.Sprintf(`
resource "valgrid_namespace" "test" {
  name = "acc-alerts-%[1]s"
}

resource "valgrid_alert_channel" "email" {
  kind          = "email"
  name          = %[2]q
  email         = "oncall-%[1]s@example.com"
  namespace_ids = %[3]s
}

resource "valgrid_alert_channel" "slack" {
  kind              = "slack"
  name              = "Ops %[1]s"
  slack_webhook_url = "https://hooks.slack.com/services/T000/B000/acc%[1]s"
  enabled           = %[4]t
}

resource "valgrid_alert_channel" "teams" {
  kind              = "teams"
  name              = "Teams %[1]s"
  teams_webhook_url = "https://default%[1]s.d1.environment.api.powerplatform.com:443/powerautomate/automations/direct/workflows/x/triggers/manual/paths/invoke?api-version=1&sig=acc%[1]s"
}

resource "valgrid_alert_channel" "pagerduty" {
  kind                      = "pagerduty"
  name                      = "Pager %[1]s"
  pagerduty_integration_key = "0123456789abcdef01234567%[1]s"
}
`, suffix, emailName, namespaces, slackEnabled)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config("On-call", "[valgrid_namespace.test.id]", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_alert_channel.email", "namespace_ids.#", "1"),
					resource.TestCheckResourceAttr("valgrid_alert_channel.email", "enabled", "true"),
					resource.TestCheckResourceAttr("valgrid_alert_channel.slack", "enabled", "false"),
					resource.TestCheckResourceAttr("valgrid_alert_channel.slack", "slack_webhook_hint", "…"+suffix[len(suffix)-4:]),
					resource.TestCheckResourceAttr("valgrid_alert_channel.slack", "namespace_ids.#", "0"),
					resource.TestCheckResourceAttr("valgrid_alert_channel.teams", "teams_webhook_hint", "…"+suffix[len(suffix)-4:]),
					resource.TestCheckResourceAttr("valgrid_alert_channel.teams", "slack_webhook_hint", ""),
					resource.TestCheckResourceAttr("valgrid_alert_channel.pagerduty", "pagerduty_key_hint", "…"+suffix[len(suffix)-4:]),
				),
			},
			{
				// Name, namespaces and enabled change in place.
				Config: config("On-call team", "[]", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("valgrid_alert_channel.email", plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction("valgrid_alert_channel.slack", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_alert_channel.email", "name", "On-call team"),
					resource.TestCheckResourceAttr("valgrid_alert_channel.email", "namespace_ids.#", "0"),
					resource.TestCheckResourceAttr("valgrid_alert_channel.slack", "enabled", "true"),
				),
			},
			{
				ResourceName:            "valgrid_alert_channel.slack",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"slack_webhook_url"},
			},
			{
				ResourceName:            "valgrid_alert_channel.teams",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"teams_webhook_url"},
			},
			{
				ResourceName:            "valgrid_alert_channel.pagerduty",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"pagerduty_integration_key"},
			},
			{
				ResourceName:      "valgrid_alert_channel.email",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccWebhooks(t *testing.T) {
	suffix := acctest.RandString(8)
	// A public address, so the API accepts it without DNS. The endpoint only
	// wants events this test doesn't cause, so nothing is sent to it.
	config := func(description, events, namespaces string, enabled bool) string {
		return fmt.Sprintf(`
resource "valgrid_namespace" "test" {
  name = "acc-webhooks-%[1]s"
}

resource "valgrid_webhook" "test" {
  url           = "https://93.184.216.34/valgrid-acc-%[1]s"
  description   = %[2]q
  event_types   = %[3]s
  namespace_ids = %[4]s
  enabled       = %[5]t
}
`, suffix, description, events, namespaces, enabled)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config("Incident bot", `["agent.health_changed"]`, "[valgrid_namespace.test.id]", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("valgrid_webhook.test", "secret", regexp.MustCompile(`^whsec_`)),
					resource.TestCheckResourceAttr("valgrid_webhook.test", "event_types.#", "1"),
					resource.TestCheckResourceAttr("valgrid_webhook.test", "namespace_ids.#", "1"),
					resource.TestCheckResourceAttr("valgrid_webhook.test", "enabled", "false"),
				),
			},
			{
				// Everything changes in place and the secret stays.
				Config: config("", `["agent.health_changed", "change_request.*"]`, "[]", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("valgrid_webhook.test", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_webhook.test", "description", ""),
					resource.TestCheckResourceAttr("valgrid_webhook.test", "event_types.#", "2"),
					resource.TestCheckResourceAttr("valgrid_webhook.test", "namespace_ids.#", "0"),
					resource.TestCheckResourceAttr("valgrid_webhook.test", "enabled", "true"),
					resource.TestMatchResourceAttr("valgrid_webhook.test", "secret", regexp.MustCompile(`^whsec_`)),
				),
			},
			{
				ResourceName:            "valgrid_webhook.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret"},
			},
		},
	})
}

func TestAccWebhookValidation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: `
resource "valgrid_webhook" "x" {
  url         = "http://93.184.216.34/x"
  event_types = ["*"]
}
`,
				ExpectError: regexp.MustCompile(`https://`),
			},
			{
				Config: `
resource "valgrid_webhook" "x" {
  url         = "https://93.184.216.34/x"
  event_types = ["Zone Created"]
}
`,
				ExpectError: regexp.MustCompile(`event type`),
			},
		},
	})
}

func TestAccAlertChannelValidation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: `
resource "valgrid_alert_channel" "x" {
  kind = "email"
  name = "x"
}`,
				ExpectError: regexp.MustCompile(`email channel needs email`),
			},
			{
				Config: `
resource "valgrid_alert_channel" "x" {
  kind              = "slack"
  name              = "x"
  slack_webhook_url = "https://example.com/services/a"
}`,
				ExpectError: regexp.MustCompile(`Slack incoming webhook URL`),
			},
			{
				Config: `
resource "valgrid_alert_channel" "x" {
  kind              = "teams"
  name              = "x"
  teams_webhook_url = "https://acme.webhook.office.com/webhookb2/a"
}`,
				ExpectError: regexp.MustCompile(`Microsoft Teams workflow webhook URL`),
			},
		},
	})
}

func TestAccChecks(t *testing.T) {
	suffix := acctest.RandString(8)
	config := func(check string) string {
		return fmt.Sprintf(`
resource "valgrid_namespace" "test" {
  name = "acc-checks-%[1]s"
}

resource "valgrid_zone" "test" {
  namespace_id = valgrid_namespace.test.id
  name         = "acc-checks.internal"
}

resource "valgrid_agent" "test" {
  namespace_id = valgrid_namespace.test.id
  name         = "acc-checks-%[1]s"
}

resource "valgrid_check" "test" {
  namespace_id = valgrid_namespace.test.id
%[2]s
}
`, suffix, check)
	}
	updated := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction("valgrid_check.test", plancheck.ResourceActionUpdate),
	}}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config(`
  name     = "Payroll"
  hostname = "Payroll.${valgrid_zone.test.name}."
  kind     = "https"
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_check.test", "port", "443"),
					resource.TestCheckResourceAttr("valgrid_check.test", "path", "/"),
					resource.TestCheckResourceAttr("valgrid_check.test", "skip_tls_verify", "false"),
					resource.TestCheckResourceAttrSet("valgrid_check.test", "interval_seconds"),
					resource.TestCheckResourceAttr("valgrid_check.test", "agent_ids.#", "0"),
					resource.TestCheckResourceAttr("valgrid_check.test", "enabled", "true"),
				),
			},
			{
				// Respelling the hostname changes nothing.
				Config: config(`
  name     = "Payroll"
  hostname = "payroll.${valgrid_zone.test.name}"
  kind     = "https"
`),
				PlanOnly: true,
			},
			{
				Config: config(`
  name             = "Payroll page"
  hostname         = "payroll.${valgrid_zone.test.name}"
  kind             = "https"
  port             = 8443
  path             = "/healthz?full=1"
  skip_tls_verify  = true
  interval_seconds = 600
  agent_ids        = [valgrid_agent.test.id]
  enabled          = false
`),
				ConfigPlanChecks: updated,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_check.test", "name", "Payroll page"),
					resource.TestCheckResourceAttr("valgrid_check.test", "port", "8443"),
					resource.TestCheckResourceAttr("valgrid_check.test", "path", "/healthz?full=1"),
					resource.TestCheckResourceAttr("valgrid_check.test", "skip_tls_verify", "true"),
					resource.TestCheckResourceAttr("valgrid_check.test", "interval_seconds", "600"),
					resource.TestCheckResourceAttr("valgrid_check.test", "agent_ids.#", "1"),
					resource.TestCheckResourceAttr("valgrid_check.test", "enabled", "false"),
				),
			},
			{
				ResourceName:      "valgrid_check.test",
				ImportState:       true,
				ImportStateVerify: true,
				// The state keeps the first spelling of the hostname.
				ImportStateVerifyIgnore: []string{"hostname"},
			},
			{
				// Without port and path, the check goes back to the usual ones.
				Config: config(`
  name     = "Payroll page"
  hostname = "payroll.${valgrid_zone.test.name}"
  kind     = "https"
`),
				ConfigPlanChecks: updated,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_check.test", "port", "443"),
					resource.TestCheckResourceAttr("valgrid_check.test", "path", "/"),
					resource.TestCheckResourceAttr("valgrid_check.test", "interval_seconds", "600"),
					resource.TestCheckResourceAttr("valgrid_check.test", "agent_ids.#", "0"),
				),
			},
			{
				Config: config(`
  name     = "Payroll page"
  hostname = "payroll.${valgrid_zone.test.name}"
  kind     = "tcp"
  port     = 443
`),
				ConfigPlanChecks: updated,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_check.test", "port", "443"),
					resource.TestCheckNoResourceAttr("valgrid_check.test", "path"),
				),
			},
			{
				Config: config(`
  name     = "Payroll page"
  hostname = "payroll.${valgrid_zone.test.name}"
  kind     = "dns"
`),
				ConfigPlanChecks: updated,
				Check:            resource.TestCheckNoResourceAttr("valgrid_check.test", "port"),
			},
			{
				ResourceName:      "valgrid_check.test",
				ImportState:       true,
				ImportStateVerify: true,
				// The state keeps the first spelling of the hostname.
				ImportStateVerifyIgnore: []string{"hostname"},
			},
		},
	})
}

func TestAccCheckFailover(t *testing.T) {
	suffix := strings.ToLower(acctest.RandString(8))
	config := func(failover string) string {
		return fmt.Sprintf(`
resource "valgrid_namespace" "test" {
  name = "acc-failover-%[1]s"
}

resource "valgrid_zone" "test" {
  namespace_id = valgrid_namespace.test.id
  name         = "failover-%[1]s.internal"
}

resource "valgrid_rrset" "app" {
  zone_id = valgrid_zone.test.id
  name    = "app"
  type    = "A"
  records = ["10.20.4.17", "10.20.4.18"]
}

resource "valgrid_check" "test" {
  namespace_id = valgrid_namespace.test.id
  name         = "App"
  hostname     = "app.${valgrid_zone.test.name}"
  kind         = "https"
%[2]s
  depends_on = [valgrid_rrset.app]
}
`, suffix, failover)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps: []resource.TestStep{
			{
				Config: config(`  failover = { mode = "backup", backup_address = "10.30.4.17" }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_check.test", "failover.mode", "backup"),
					resource.TestCheckResourceAttr("valgrid_check.test", "failover.backup_address", "10.30.4.17"),
					resource.TestCheckResourceAttr("valgrid_check.test", "failover.switch_back", "after_5_checks"),
				),
			},
			{ResourceName: "valgrid_check.test", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"hostname"}},
			{
				Config: config(`  failover = { mode = "backup", backup_address = "lb.example.com" }`),
				Check:  resource.TestCheckResourceAttr("valgrid_check.test", "failover.backup_address", "lb.example.com"),
			},
			{
				Config: config(`  failover = { mode = "leave_out", switch_back = "never" }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("valgrid_check.test", "failover.mode", "leave_out"),
					resource.TestCheckNoResourceAttr("valgrid_check.test", "failover.backup_address"),
					resource.TestCheckResourceAttr("valgrid_check.test", "failover.switch_back", "never"),
				),
			},
			{
				Config: config(""),
				Check:  resource.TestCheckNoResourceAttr("valgrid_check.test", "failover.mode"),
			},
		},
	})
}

func TestAccCheckValidation(t *testing.T) {
	tests := []struct {
		name, check string
		want        *regexp.Regexp
	}{
		{"tcp without a port", `kind = "tcp"`, regexp.MustCompile(`tcp check needs port`)},
		{"dns with a port", "kind = \"dns\"\n  port = 53", regexp.MustCompile(`dns check has no port`)},
		{"tcp with a path", "kind = \"tcp\"\n  port = 80\n  path = \"/\"", regexp.MustCompile(`Only an http or https check has path`)},
		{"http with skip_tls_verify", "kind = \"http\"\n  skip_tls_verify = true", regexp.MustCompile(`Only an https check has\s+skip_tls_verify`)},
		{"path that needs encoding", "kind = \"http\"\n  path = \"/é\"", regexp.MustCompile(`percent-encoded`)},
		{"interval too short", "kind = \"dns\"\n  interval_seconds = 10", regexp.MustCompile(`between 60 and 3600`)},
		{"dns with failover", "kind = \"dns\"\n  failover = { mode = \"leave_out\" }", regexp.MustCompile(`can't have\s+failover`)},
		{"backup without an address", "kind = \"http\"\n  failover = { mode = \"backup\" }", regexp.MustCompile(`needs\s+backup_address`)},
		{"address with leave_out", "kind = \"http\"\n  failover = { mode = \"leave_out\", backup_address = \"10.0.0.1\" }", regexp.MustCompile(`Only the mode backup`)},
		{"long backup address", "kind = \"http\"\n  failover = { mode = \"backup\", backup_address = \"fd00:0::17\" }", regexp.MustCompile(`shortest\s+form`)},
		{"backup hostname with a dot at the end", "kind = \"http\"\n  failover = { mode = \"backup\", backup_address = \"app2.corp.internal.\" }", regexp.MustCompile(`trailing\s+dot`)},
		{"mistyped backup address", "kind = \"http\"\n  failover = { mode = \"backup\", backup_address = \"10.0.0.300\" }", regexp.MustCompile(`full\s+hostname`)},
		{"unknown kind", `kind = "icmp"`, regexp.MustCompile(`must be one of`)},
	}
	var steps []resource.TestStep
	for _, tt := range tests {
		steps = append(steps, resource.TestStep{
			Config: fmt.Sprintf(`
# %s
resource "valgrid_check" "x" {
  namespace_id = "0193b7e4-6f1a-7c2e-9d4b-5a6c7d8e9f07"
  name         = "x"
  hostname     = "x.corp.internal"
  %s
}`, tt.name, tt.check),
			ExpectError: tt.want,
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testProviders,
		Steps:                    steps,
	})
}
