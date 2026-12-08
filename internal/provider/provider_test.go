package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// Acceptance tests (TF_ACC=1) run against a real Valgrid API given by
// VALGRID_API_URL and VALGRID_API_KEY. The key needs every permission. Use a
// test tenant: the tests create and delete objects.
var testProviders = map[string]func() (tfprotov6.ProviderServer, error){
	"valgrid": providerserver.NewProtocol6WithError(New("test")()),
}

func testAccPreCheck(t *testing.T) {
	t.Helper()
	if os.Getenv(envAPIKey) == "" || os.Getenv(envEndpoint) == "" {
		t.Fatalf("%s and %s must be set for acceptance tests", envEndpoint, envAPIKey)
	}
}
