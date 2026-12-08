// Command terraform-provider-valgrid is the Terraform and OpenTofu provider
// for Valgrid, the managed internal DNS service.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/valgridhq/terraform-provider-valgrid/internal/provider"
)

// version is set by GoReleaser at build time.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers such as delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/valgridhq/valgrid",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
