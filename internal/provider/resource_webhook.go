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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*webhookResource)(nil)
	_ resource.ResourceWithImportState = (*webhookResource)(nil)
)

// eventTypePattern is the shape of an event type pattern: a type such as
// zone.created, "<resource>.*" or "*". The API checks it against its
// catalog.
var eventTypePattern = regexp.MustCompile(`^(\*|[a-z_]+\.(\*|[a-z_]+))$`)

func newWebhookResource() resource.Resource { return &webhookResource{} }

type webhookResource struct{ resourceBase }

type webhookModel struct {
	ID             types.String `tfsdk:"id"`
	URL            types.String `tfsdk:"url"`
	Description    types.String `tfsdk:"description"`
	EventTypes     types.Set    `tfsdk:"event_types"`
	NamespaceIDs   types.Set    `tfsdk:"namespace_ids"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	DisabledReason types.String `tfsdk:"disabled_reason"`
	Secret         types.String `tfsdk:"secret"`
}

// fill copies what the API returns. The secret is returned only on create,
// so otherwise it stays as it is in state.
func (m *webhookModel) fill(webhook *client.Webhook) {
	m.ID = types.StringValue(webhook.ID)
	m.URL = types.StringValue(webhook.URL)
	m.Description = types.StringValue(webhook.Description)
	m.EventTypes = stringSet(webhook.EventTypes)
	m.NamespaceIDs = stringSet(webhook.NamespaceIDs)
	m.Enabled = types.BoolValue(webhook.Enabled)
	m.DisabledReason = types.StringValue(webhook.DisabledReason)
	if webhook.Secret != "" {
		m.Secret = types.StringValue(webhook.Secret)
	} else if m.Secret.IsUnknown() {
		m.Secret = types.StringNull()
	}
}

func stringSet(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func (r *webhookResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook"
}

func (r *webhookResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An HTTPS endpoint that gets the organization's events (zone, record, agent health and other changes) as " +
			"signed webhooks. Needs the Pro plan or higher. The signing secret is in `secret` after creation.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Webhook ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"url": schema.StringAttribute{
				Required:    true,
				Description: "The endpoint's `https://` URL. Its host must resolve to public addresses.",
				Validators:  []validator.String{stringvalidator.LengthBetween(9, 2048), stringvalidator.RegexMatches(regexp.MustCompile(`^https://`), "must start with https://")},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "What the endpoint is for.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(255), trimmedValidator()},
			},
			"event_types": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Event types to send, such as `agent.health_changed`, `<resource>.*` for every event of a resource, or `*` for all.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.RegexMatches(eventTypePattern, "must be an event type, <resource>.* or *")),
				},
			},
			"namespace_ids": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				Description: "Only send events of these namespaces, which leaves out events that belong to none, such as users " +
					"and API tokens. Empty (the default) means every event.",
				Validators: []validator.Set{setvalidator.ValueStringsAre(uuidValidator())},
			},
			"enabled": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
				Description: "Whether the endpoint gets events. Defaults to true. Valgrid turns off an endpoint whose deliveries " +
					"fail for 3 days; the next apply turns it on again.",
			},
			"disabled_reason": schema.StringAttribute{
				Computed:    true,
				Description: "Why Valgrid turned the endpoint off, if it did.",
			},
			"secret": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "The signing secret (`whsec_...`), set when the endpoint is created. It is never returned again, so " +
					"it is empty after an import.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

// setStrings reads a set of strings, or reports an error on attribute.
func setStrings(ctx context.Context, set types.Set, attribute string, resp interface {
	AddAttributeError(path.Path, string, string)
}) ([]string, bool) {
	values := []string{}
	if set.IsNull() || set.IsUnknown() {
		return values, true
	}
	if set.ElementsAs(ctx, &values, false).HasError() {
		resp.AddAttributeError(path.Root(attribute), "Invalid "+attribute, attribute+" must be strings.")
		return nil, false
	}
	return values, true
}

func (r *webhookResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan webhookModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	events, ok := setStrings(ctx, plan.EventTypes, "event_types", &resp.Diagnostics)
	if !ok {
		return
	}
	ids, ok := setStrings(ctx, plan.NamespaceIDs, "namespace_ids", &resp.Diagnostics)
	if !ok {
		return
	}
	webhook, err := r.client.CreateWebhook(ctx, client.WebhookCreate{
		URL:          plan.URL.ValueString(),
		Description:  plan.Description.ValueString(),
		EventTypes:   events,
		NamespaceIDs: ids,
		Enabled:      plan.Enabled.ValueBool(),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create webhook", err)
		return
	}
	plan.fill(webhook)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *webhookResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state webhookModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	webhook, err := r.client.GetWebhook(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read webhook", err)
		return
	}
	state.fill(webhook)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *webhookResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state webhookModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.WebhookUpdate{URL: changedString(plan.URL, state.URL), Description: changedString(plan.Description, state.Description)}
	if !plan.EventTypes.Equal(state.EventTypes) {
		events, ok := setStrings(ctx, plan.EventTypes, "event_types", &resp.Diagnostics)
		if !ok {
			return
		}
		in.EventTypes = &events
	}
	if !plan.NamespaceIDs.Equal(state.NamespaceIDs) {
		ids, ok := setStrings(ctx, plan.NamespaceIDs, "namespace_ids", &resp.Diagnostics)
		if !ok {
			return
		}
		in.NamespaceIDs = &ids
	}
	if !plan.Enabled.Equal(state.Enabled) {
		enabled := plan.Enabled.ValueBool()
		in.Enabled = &enabled
	}
	webhook, err := r.client.UpdateWebhook(ctx, state.ID.ValueString(), in)
	if err != nil {
		apiError(&resp.Diagnostics, "update webhook", err)
		return
	}
	plan.Secret = state.Secret
	plan.fill(webhook)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *webhookResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state webhookModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteWebhook(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete webhook", err)
	}
}

func (r *webhookResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
