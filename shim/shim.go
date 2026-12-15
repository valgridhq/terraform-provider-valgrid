// Package shim exposes the Valgrid Terraform provider to other Go modules.
// The Pulumi provider (pulumi-valgrid) bridges it from here, so both tools
// share one implementation. It is not meant for anything else, and its API
// can change with any release.
package shim

import (
	"github.com/hashicorp/terraform-plugin-framework/provider"

	internal "github.com/valgridhq/terraform-provider-valgrid/internal/provider"
)

// New returns a factory for the Valgrid provider whose API requests carry
// product/version as their User-Agent, for example pulumi-valgrid/0.1.0.
func New(product, version string) func() provider.Provider {
	return internal.NewForProduct(product, version)
}
