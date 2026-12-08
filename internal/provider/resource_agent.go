package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*agentResource)(nil)
	_ resource.ResourceWithImportState = (*agentResource)(nil)
)

func newAgentResource() resource.Resource { return &agentResource{} }

type agentResource struct{ resourceBase }

type agentModel struct {
	ID          types.String `tfsdk:"id"`
	NamespaceID types.String `tfsdk:"namespace_id"`
	Name        types.String `tfsdk:"name"`
	Credential  types.String `tfsdk:"credential"`
}

func (m *agentModel) fill(agent *client.Agent) {
	m.ID = types.StringValue(agent.ID)
	m.NamespaceID = types.StringValue(agent.NamespaceID)
	m.Name = types.StringValue(agent.Name)
	if agent.Credential != "" {
		m.Credential = types.StringValue(agent.Credential)
	}
}

func (r *agentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *agentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Registers a DNS agent for a namespace. The agent uses `credential` to fetch the namespace's configuration " +
			"and render zone files for BIND or CoreDNS. Deleting the resource revokes the credential; replace the resource " +
			"(`terraform apply -replace`) to rotate it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Agent ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"namespace_id": schema.StringAttribute{
				Required:      true,
				Description:   "Namespace whose configuration the agent serves. Changing it registers a new agent.",
				Validators:    []validator.String{uuidValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Agent name, unique in the namespace, such as the host it runs on.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 255), trimmedValidator()},
			},
			"credential": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "Bearer credential of the agent (`vga_…`). Valgrid shows it only once, so it is kept in the " +
					"Terraform state; use a state backend that encrypts state. It is empty for imported agents.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *agentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	agent, err := r.client.CreateAgent(ctx, client.AgentCreate{
		NamespaceID: plan.NamespaceID.ValueString(),
		Name:        plan.Name.ValueString(),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "register agent", err)
		return
	}
	plan.fill(agent)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	agent, err := r.client.GetAgent(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read agent", err)
		return
	}
	state.fill(agent)
	if state.Credential.IsNull() || state.Credential.IsUnknown() {
		state.Credential = types.StringValue("")
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *agentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	agent, err := r.client.UpdateAgent(ctx, state.ID.ValueString(), client.AgentUpdate{Name: changedString(plan.Name, state.Name)})
	if err != nil {
		apiError(&resp.Diagnostics, "update agent", err)
		return
	}
	plan.fill(agent)
	plan.Credential = state.Credential
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteAgent(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete agent", err)
	}
}

func (r *agentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
