package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*userResource)(nil)
	_ resource.ResourceWithImportState = (*userResource)(nil)
)

func newUserResource() resource.Resource { return &userResource{} }

type userResource struct{ resourceBase }

type userModel struct {
	ID        types.String `tfsdk:"id"`
	FirstName types.String `tfsdk:"first_name"`
	LastName  types.String `tfsdk:"last_name"`
	Email     types.String `tfsdk:"email"`
	TeamID    types.String `tfsdk:"team_id"`
	Role      types.String `tfsdk:"role"`
	AvatarURL types.String `tfsdk:"avatar_url"`
}

func (m *userModel) fill(user *client.User) {
	m.ID = types.StringValue(user.ID)
	m.FirstName = types.StringValue(user.FirstName)
	m.LastName = types.StringValue(user.LastName)
	m.Email = types.StringValue(user.Email)
	m.TeamID = types.StringValue(user.TeamID)
	m.Role = types.StringValue(user.Role)
	m.AvatarURL = types.StringValue(user.AvatarURL)
}

func (r *userResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *userResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	nameValidators := []validator.String{stringvalidator.LengthBetween(1, 255), trimmedValidator()}
	resp.Schema = schema.Schema{
		Description: "A person who can sign in to Valgrid. Deleting a user also revokes their API tokens. " +
			"The user that owns the provider's API token can't delete itself.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "User ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"first_name": schema.StringAttribute{Required: true, Description: "First name.", Validators: nameValidators},
			"last_name":  schema.StringAttribute{Required: true, Description: "Last name.", Validators: nameValidators},
			"email": schema.StringAttribute{
				Required:    true,
				Description: "Email address the user signs in with, unique in the tenant ignoring case.",
				Validators:  []validator.String{stringvalidator.LengthBetween(3, 255), trimmedValidator()},
			},
			"team_id": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Team of the user. Defaults to the Default team.",
				Validators:    []validator.String{uuidValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"role": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "`owner` (can do everything), `admin` (everything except managing users) or `operator` (namespaces, zones and records, and their own API tokens). Defaults to `operator`.",
				Validators:    []validator.String{stringvalidator.OneOf("owner", "admin", "operator")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"avatar_url": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "http or https URL of the user's picture.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(255)},
			},
		},
	}
}

func (r *userResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan userModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.UserInput{
		FirstName: stringPointer(plan.FirstName),
		LastName:  stringPointer(plan.LastName),
		Email:     stringPointer(plan.Email),
		TeamID:    stringPointer(plan.TeamID),
		Role:      stringPointer(plan.Role),
	}
	if plan.AvatarURL.ValueString() != "" {
		in.AvatarURL = stringPointer(plan.AvatarURL)
	}
	user, err := r.client.CreateUser(ctx, in)
	if err != nil {
		apiError(&resp.Diagnostics, "create user", err)
		return
	}
	plan.fill(user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *userResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state userModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	user, err := r.client.GetUser(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read user", err)
		return
	}
	state.fill(user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *userResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state userModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	user, err := r.client.UpdateUser(ctx, state.ID.ValueString(), client.UserInput{
		FirstName: changedString(plan.FirstName, state.FirstName),
		LastName:  changedString(plan.LastName, state.LastName),
		Email:     changedString(plan.Email, state.Email),
		TeamID:    changedString(plan.TeamID, state.TeamID),
		Role:      changedString(plan.Role, state.Role),
		AvatarURL: changedString(plan.AvatarURL, state.AvatarURL),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "update user", err)
		return
	}
	plan.fill(user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *userResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state userModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteUser(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete user", err)
	}
}

func (r *userResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
