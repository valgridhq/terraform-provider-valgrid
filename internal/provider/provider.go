// Package provider implements the Valgrid Terraform provider.
package provider

import (
	"context"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

const (
	envEndpoint = "VALGRID_API_URL"
	envAPIKey   = "VALGRID_API_KEY"
)

var _ provider.Provider = (*valgridProvider)(nil)

// New returns a function that creates the provider, for providerserver.
func New(version string) func() provider.Provider {
	return NewForProduct("terraform-provider-valgrid", version)
}

// NewForProduct is New for another tool built on this provider, such as the
// Pulumi provider: API requests carry product/version as their User-Agent.
func NewForProduct(product, version string) func() provider.Provider {
	return func() provider.Provider {
		return &valgridProvider{product: product, version: version}
	}
}

type valgridProvider struct {
	product string
	version string
}

type providerModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	APIKey   types.String `tfsdk:"api_key"`
}

func (p *valgridProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "valgrid"
	resp.Version = p.version
}

func (p *valgridProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage Valgrid namespaces, DNS zones and records, agents, teams, users and API tokens.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional: true,
				Description: "URL of the Valgrid API. Defaults to the `" + envEndpoint + "` environment variable, then to `" +
					client.DefaultEndpoint + "`.",
			},
			"api_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Valgrid API token. Defaults to the `" + envAPIKey + "` environment variable. " +
					"The token's permissions limit what the provider can manage.",
			},
		},
	}
}

func (p *valgridProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Endpoint.IsUnknown() || config.APIKey.IsUnknown() {
		// Values come from resources not created yet; Terraform calls
		// Configure again once they are known.
		return
	}

	endpoint := os.Getenv(envEndpoint)
	if !config.Endpoint.IsNull() {
		endpoint = config.Endpoint.ValueString()
	}
	if endpoint == "" {
		endpoint = client.DefaultEndpoint
	}
	apiKey := os.Getenv(envAPIKey)
	if !config.APIKey.IsNull() {
		apiKey = config.APIKey.ValueString()
	}
	if apiKey == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "Missing Valgrid API key",
			"Set api_key in the provider block or the "+envAPIKey+" environment variable to a Valgrid API token. "+
				"Create one in the Valgrid control panel under API tokens, or with: vg create token.")
		return
	}

	c, err := client.New(endpoint, apiKey, fmt.Sprintf("%s/%s", p.product, p.version))
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("endpoint"), "Invalid Valgrid provider configuration", err.Error())
		return
	}
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *valgridProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newNamespaceResource,
		newTeamResource,
		newUserResource,
		newZoneResource,
		newRRSetResource,
		newAgentResource,
		newAPITokenResource,
		newAlertChannelResource,
		newWebhookResource,
		newCheckResource,
	}
}

func (p *valgridProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newNamespaceDataSource,
		newTeamDataSource,
		newUserDataSource,
		newZoneDataSource,
		newRRSetDataSource,
	}
}

// clientFrom returns the configured client from provider data, adding an
// error when the data has an unexpected type. A nil result without an error
// means the provider is not configured yet.
func clientFrom(data any, diags *diag.Diagnostics) *client.Client {
	if data == nil {
		return nil
	}
	c, ok := data.(*client.Client)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T. Please report this issue.", data))
		return nil
	}
	return c
}

// apiError adds an error diagnostic for a failed API call.
func apiError(diags *diag.Diagnostics, action string, err error) {
	diags.AddError("Valgrid API error", fmt.Sprintf("Could not %s: %s", action, err))
}
