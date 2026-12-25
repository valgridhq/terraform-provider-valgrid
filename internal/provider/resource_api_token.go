package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*apiTokenResource)(nil)
	_ resource.ResourceWithImportState = (*apiTokenResource)(nil)
)

// permissions are the permissions an API token can hold.
var permissions = []string{
	"namespace:read", "namespace:write",
	"team:read", "team:write",
	"user:read", "user:write",
	"zone:read", "zone:write",
	"config:read", "config:restore",
	"agent:read", "agent:write",
	"token:read", "token:write",
	"audit:read",
	"alert:read", "alert:write",
	"check:read", "check:write",
	"change:read", "change:write", "change:approve",
	"webhook:read", "webhook:write", "event:read",
	"sso:read", "sso:write",
}

func newAPITokenResource() resource.Resource { return &apiTokenResource{} }

type apiTokenResource struct{ resourceBase }

type apiTokenModel struct {
	ID          types.String `tfsdk:"id"`
	UserID      types.String `tfsdk:"user_id"`
	Description types.String `tfsdk:"description"`
	Permissions types.Set    `tfsdk:"permissions"`
	ExpiresAt   types.String `tfsdk:"expires_at"`
	Credential  types.String `tfsdk:"credential"`
}

func (m *apiTokenModel) fill(ctx context.Context, token *client.Token) {
	m.ID = types.StringValue(token.ID)
	m.UserID = types.StringValue(token.UserID)
	m.Description = types.StringValue(token.Description)
	m.Permissions, _ = types.SetValueFrom(ctx, types.StringType, token.Permissions)
	expires := token.ExpiresAt.UTC().Format(time.RFC3339)
	// Keep the configured spelling of the same instant.
	if configured, err := time.Parse(time.RFC3339, m.ExpiresAt.ValueString()); err != nil || !configured.Equal(token.ExpiresAt) {
		m.ExpiresAt = types.StringValue(expires)
	}
	if token.Credential != "" {
		m.Credential = types.StringValue(token.Credential)
	}
}

func (r *apiTokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_token"
}

func (r *apiTokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An API token for automation, such as a CI job. The token belongs to the user of the provider's own API " +
			"token, and its permissions must be a subset of that token's. A token that has expired or was revoked is created " +
			"again on the next apply.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Token ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"user_id": schema.StringAttribute{
				Computed:      true,
				Description:   "User the token belongs to.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "What the token is for.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(255), trimmedValidator()},
			},
			"permissions": schema.SetAttribute{
				Required:      true,
				ElementType:   types.StringType,
				Description:   "Permissions of the token, such as `zone:read` and `zone:write`. Changing them creates a new token.",
				Validators:    []validator.Set{setvalidator.SizeAtLeast(1), setvalidator.ValueStringsAre(stringvalidator.OneOf(permissions...))},
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"expires_at": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "When the token expires, in RFC 3339 form such as `2027-06-30T00:00:00Z`. Defaults to 30 days after " +
					"creation; at most one year ahead. Changing it creates a new token.",
				Validators: []validator.String{rfc3339Validator{}},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
			},
			"credential": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "Bearer credential of the token. Valgrid shows it only once, so it is kept in the Terraform " +
					"state; use a state backend that encrypts state. It is empty for imported tokens.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *apiTokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.TokenCreate{Description: plan.Description.ValueString()}
	resp.Diagnostics.Append(plan.Permissions.ElementsAs(ctx, &in.Permissions, false)...)
	if !plan.ExpiresAt.IsNull() && !plan.ExpiresAt.IsUnknown() {
		expires, err := time.Parse(time.RFC3339, plan.ExpiresAt.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("expires_at"), "Invalid expiry", err.Error())
		}
		in.ExpiresAt = &expires
	}
	if resp.Diagnostics.HasError() {
		return
	}
	token, err := r.client.CreateToken(ctx, in)
	if err != nil {
		apiError(&resp.Diagnostics, "create API token", err)
		return
	}
	plan.fill(ctx, token)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apiTokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	token, err := r.client.GetToken(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read API token", err)
		return
	}
	if token.Revoked || !token.ExpiresAt.After(time.Now()) {
		resp.State.RemoveResource(ctx)
		return
	}
	state.fill(ctx, token)
	if state.Credential.IsNull() || state.Credential.IsUnknown() {
		state.Credential = types.StringValue("")
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *apiTokenResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	token, err := r.client.UpdateToken(ctx, state.ID.ValueString(), client.TokenUpdate{
		Description: changedString(plan.Description, state.Description),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "update API token", err)
		return
	}
	plan.fill(ctx, token)
	plan.Credential = state.Credential
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apiTokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteToken(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "revoke API token", err)
	}
}

func (r *apiTokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
