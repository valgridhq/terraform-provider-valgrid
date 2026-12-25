package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = (*alertChannelResource)(nil)
	_ resource.ResourceWithImportState    = (*alertChannelResource)(nil)
	_ resource.ResourceWithValidateConfig = (*alertChannelResource)(nil)
)

// slackWebhookPattern is what the API accepts as a Slack incoming webhook.
var slackWebhookPattern = regexp.MustCompile(`^https://hooks\.slack(-gov)?\.com/services/\S+$`)

// teamsWebhookPattern is what the API accepts as a Teams workflow webhook.
var teamsWebhookPattern = regexp.MustCompile(`^https://[A-Za-z0-9.-]+\.environment\.api\.powerplatform\.com(:443)?/powerautomate/\S+$`)

// pagerDutyKeyPattern is what the API accepts as a PagerDuty integration key.
var pagerDutyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9]{32}$`)

func newAlertChannelResource() resource.Resource { return &alertChannelResource{} }

type alertChannelResource struct{ resourceBase }

type alertChannelModel struct {
	ID               types.String `tfsdk:"id"`
	Kind             types.String `tfsdk:"kind"`
	Name             types.String `tfsdk:"name"`
	Email            types.String `tfsdk:"email"`
	SlackWebhookURL  types.String `tfsdk:"slack_webhook_url"`
	SlackWebhookHint types.String `tfsdk:"slack_webhook_hint"`
	TeamsWebhookURL  types.String `tfsdk:"teams_webhook_url"`
	TeamsWebhookHint types.String `tfsdk:"teams_webhook_hint"`
	PagerDutyKey     types.String `tfsdk:"pagerduty_integration_key"`
	PagerDutyKeyHint types.String `tfsdk:"pagerduty_key_hint"`
	NamespaceIDs     types.Set    `tfsdk:"namespace_ids"`
	Enabled          types.Bool   `tfsdk:"enabled"`
}

// fill copies what the API returns. Webhook URLs and keys aren't returned, so they
// stay as they are in the plan or state.
func (m *alertChannelModel) fill(channel *client.AlertChannel) {
	m.ID = types.StringValue(channel.ID)
	m.Kind = types.StringValue(channel.Kind)
	m.Name = types.StringValue(channel.Name)
	if channel.Email != "" || m.Email.IsUnknown() || !m.Email.IsNull() {
		m.Email = types.StringValue(channel.Email)
	}
	m.SlackWebhookHint = types.StringValue(channel.SlackWebhookHint)
	m.TeamsWebhookHint = types.StringValue(channel.TeamsWebhookHint)
	m.PagerDutyKeyHint = types.StringValue(channel.PagerDutyKeyHint)
	ids := make([]attr.Value, 0, len(channel.NamespaceIDs))
	for _, id := range channel.NamespaceIDs {
		ids = append(ids, types.StringValue(id))
	}
	m.NamespaceIDs = types.SetValueMust(types.StringType, ids)
	m.Enabled = types.BoolValue(channel.Enabled)
}

func (r *alertChannelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert_channel"
}

func (r *alertChannelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Sends alerts (an agent stopped checking in, failed to apply its configuration, or fell behind; a check failed) " +
			"to an email address, a Slack channel, a Microsoft Teams channel or a PagerDuty service, besides the owners and admins who get them by email. All but email need " +
			"the Pro plan or higher. Changing the kind, address, webhook or key creates a new channel.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Alert channel ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"kind": schema.StringAttribute{
				Required:      true,
				Description:   "`email`, `slack`, `teams` or `pagerduty`.",
				Validators:    []validator.String{stringvalidator.OneOf("email", "slack", "teams", "pagerduty")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Channel name, such as `On-call`.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 255), trimmedValidator()},
			},
			"email": schema.StringAttribute{
				Optional:      true,
				Description:   "Address of an `email` channel.",
				Validators:    []validator.String{stringvalidator.LengthBetween(3, 320), trimmedValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"slack_webhook_url": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Slack incoming webhook URL of a `slack` channel (`https://hooks.slack.com/services/…`). Valgrid " +
					"stores it encrypted and never returns it, so Terraform keeps it in state and can't see changes made " +
					"elsewhere; changing it creates a new channel. After an import, the configured URL is stored as is.",
				Validators:    []validator.String{stringvalidator.RegexMatches(slackWebhookPattern, "must be a Slack incoming webhook URL")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(webhookChanged, "A new webhook creates a new channel.", "A new webhook creates a new channel.")},
			},
			"slack_webhook_hint": schema.StringAttribute{
				Computed:      true,
				Description:   "The last characters of the Slack webhook URL.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"teams_webhook_url": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Webhook URL of the Microsoft Teams workflow of a `teams` channel " +
					"(`https://….environment.api.powerplatform.com/…`). Stored and replaced like `slack_webhook_url`.",
				Validators:    []validator.String{stringvalidator.RegexMatches(teamsWebhookPattern, "must be a Microsoft Teams workflow webhook URL")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(webhookChanged, "A new webhook creates a new channel.", "A new webhook creates a new channel.")},
			},
			"teams_webhook_hint": schema.StringAttribute{
				Computed:      true,
				Description:   "The last characters of the Teams webhook URL.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"pagerduty_integration_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Integration key of the Events API V2 integration of a `pagerduty` channel's PagerDuty service. " +
					"Stored and replaced like `slack_webhook_url`.",
				Validators:    []validator.String{stringvalidator.RegexMatches(pagerDutyKeyPattern, "must be a PagerDuty integration key (32 letters and digits)")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(webhookChanged, "A new key creates a new channel.", "A new key creates a new channel.")},
			},
			"pagerduty_key_hint": schema.StringAttribute{
				Computed:      true,
				Description:   "The last characters of the PagerDuty integration key.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"namespace_ids": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				Description: "Namespaces whose agents and checks the channel alerts about. Empty (the default) means every namespace.",
				Validators:  []validator.Set{setvalidator.ValueStringsAre(uuidValidator())},
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the channel gets alerts. Defaults to true.",
			},
		},
	}
}

// webhookChanged replaces the channel when a configured webhook or key differs
// from the one in state. An unset webhook (such as after an import, when
// state has none) changes nothing.
func webhookChanged(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	if req.ConfigValue.IsNull() || req.StateValue.IsNull() {
		return
	}
	resp.RequiresReplace = !req.ConfigValue.Equal(req.StateValue)
}

func (r *alertChannelResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config alertChannelModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Kind.IsUnknown() || config.Kind.IsNull() {
		return
	}
	kind := config.Kind.ValueString()
	if kind == "email" && config.Email.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("email"), "Missing email", "An email channel needs email.")
	}
	if kind != "email" && !config.Email.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("email"), "Unexpected email", "Only an email channel has email.")
	}
	if kind != "slack" && !config.SlackWebhookURL.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("slack_webhook_url"), "Unexpected webhook", "Only a slack channel has slack_webhook_url.")
	}
	if kind != "teams" && !config.TeamsWebhookURL.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("teams_webhook_url"), "Unexpected webhook", "Only a teams channel has teams_webhook_url.")
	}
	if kind != "pagerduty" && !config.PagerDutyKey.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("pagerduty_integration_key"), "Unexpected key", "Only a pagerduty channel has pagerduty_integration_key.")
	}
}

func namespaceIDs(ctx context.Context, set types.Set) ([]string, bool) {
	ids := []string{}
	if set.IsNull() || set.IsUnknown() {
		return ids, true
	}
	return ids, !set.ElementsAs(ctx, &ids, false).HasError()
}

func (r *alertChannelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan alertChannelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Kind.ValueString() == "slack" && plan.SlackWebhookURL.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("slack_webhook_url"), "Missing webhook", "A slack channel needs slack_webhook_url.")
		return
	}
	if plan.Kind.ValueString() == "teams" && plan.TeamsWebhookURL.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("teams_webhook_url"), "Missing webhook", "A teams channel needs teams_webhook_url.")
		return
	}
	if plan.Kind.ValueString() == "pagerduty" && plan.PagerDutyKey.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("pagerduty_integration_key"), "Missing key", "A pagerduty channel needs pagerduty_integration_key.")
		return
	}
	ids, ok := namespaceIDs(ctx, plan.NamespaceIDs)
	if !ok {
		resp.Diagnostics.AddAttributeError(path.Root("namespace_ids"), "Invalid namespace IDs", "namespace_ids must be strings.")
		return
	}
	channel, err := r.client.CreateAlertChannel(ctx, client.AlertChannelCreate{
		Kind:            plan.Kind.ValueString(),
		Name:            plan.Name.ValueString(),
		Email:           plan.Email.ValueString(),
		SlackWebhookURL: plan.SlackWebhookURL.ValueString(),
		TeamsWebhookURL: plan.TeamsWebhookURL.ValueString(),
		PagerDutyKey:    plan.PagerDutyKey.ValueString(),
		NamespaceIDs:    ids,
		Enabled:         plan.Enabled.ValueBool(),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create alert channel", err)
		return
	}
	plan.fill(channel)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *alertChannelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state alertChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	channel, err := r.client.GetAlertChannel(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read alert channel", err)
		return
	}
	state.fill(channel)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *alertChannelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state alertChannelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.AlertChannelUpdate{Name: changedString(plan.Name, state.Name)}
	if !plan.NamespaceIDs.Equal(state.NamespaceIDs) {
		ids, ok := namespaceIDs(ctx, plan.NamespaceIDs)
		if !ok {
			resp.Diagnostics.AddAttributeError(path.Root("namespace_ids"), "Invalid namespace IDs", "namespace_ids must be strings.")
			return
		}
		in.NamespaceIDs = &ids
	}
	if !plan.Enabled.Equal(state.Enabled) {
		enabled := plan.Enabled.ValueBool()
		in.Enabled = &enabled
	}
	channel, err := r.client.UpdateAlertChannel(ctx, state.ID.ValueString(), in)
	if err != nil {
		apiError(&resp.Diagnostics, "update alert channel", err)
		return
	}
	plan.fill(channel)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *alertChannelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state alertChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteAlertChannel(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete alert channel", err)
	}
}

func (r *alertChannelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
