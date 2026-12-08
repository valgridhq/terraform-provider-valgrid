package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*zoneResource)(nil)
	_ resource.ResourceWithImportState = (*zoneResource)(nil)
)

func newZoneResource() resource.Resource { return &zoneResource{} }

type zoneResource struct{ resourceBase }

type zoneModel struct {
	ID          types.String `tfsdk:"id"`
	NamespaceID types.String `tfsdk:"namespace_id"`
	Name        nameValue    `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	SOA         types.Object `tfsdk:"soa"`
}

type soaModel struct {
	PrimaryNS  nameValue   `tfsdk:"primary_ns"`
	Hostmaster nameValue   `tfsdk:"hostmaster"`
	Refresh    types.Int64 `tfsdk:"refresh"`
	Retry      types.Int64 `tfsdk:"retry"`
	Expire     types.Int64 `tfsdk:"expire"`
	Minimum    types.Int64 `tfsdk:"minimum"`
	TTL        types.Int64 `tfsdk:"ttl"`
}

var soaAttrTypes = map[string]attr.Type{
	"primary_ns": domainNameType(),
	"hostmaster": domainNameType(),
	"refresh":    types.Int64Type,
	"retry":      types.Int64Type,
	"expire":     types.Int64Type,
	"minimum":    types.Int64Type,
	"ttl":        types.Int64Type,
}

func soaObject(soa client.SOA) (types.Object, diag.Diagnostics) {
	return types.ObjectValueFrom(context.Background(), soaAttrTypes, soaModel{
		PrimaryNS:  newName(domainName, soa.PrimaryNS),
		Hostmaster: newName(domainName, soa.Hostmaster),
		Refresh:    types.Int64Value(soa.Refresh),
		Retry:      types.Int64Value(soa.Retry),
		Expire:     types.Int64Value(soa.Expire),
		Minimum:    types.Int64Value(soa.Minimum),
		TTL:        types.Int64Value(soa.TTL),
	})
}

func (m *zoneModel) fill(zone *client.Zone) diag.Diagnostics {
	m.ID = types.StringValue(zone.ID)
	m.NamespaceID = types.StringValue(zone.NamespaceID)
	m.Name = newName(domainName, zone.Name)
	m.Description = types.StringValue(zone.Description)
	var diags diag.Diagnostics
	m.SOA, diags = soaObject(zone.SOA)
	return diags
}

// soaFromObject reads an SOA object; ok is false when it is null or unknown.
func soaFromObject(ctx context.Context, object types.Object) (soaModel, bool, diag.Diagnostics) {
	var soa soaModel
	if object.IsNull() || object.IsUnknown() {
		return soa, false, nil
	}
	diags := object.As(ctx, &soa, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})
	return soa, !diags.HasError(), diags
}

func int64Pointer(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueInt64()
	return &v
}

func changedInt64(plan, state types.Int64) *int64 {
	if plan.Equal(state) {
		return nil
	}
	return int64Pointer(plan)
}

// soaInput returns the SOA fields set in plan that differ from state (all
// set fields when state is nil), or nil when there are none.
func soaInput(plan soaModel, state *soaModel) *client.SOAInput {
	in := client.SOAInput{}
	if state == nil {
		in.PrimaryNS = stringPointer(plan.PrimaryNS)
		in.Hostmaster = stringPointer(plan.Hostmaster)
		in.Refresh = int64Pointer(plan.Refresh)
		in.Retry = int64Pointer(plan.Retry)
		in.Expire = int64Pointer(plan.Expire)
		in.Minimum = int64Pointer(plan.Minimum)
		in.TTL = int64Pointer(plan.TTL)
	} else {
		in.PrimaryNS = changedName(plan.PrimaryNS, state.PrimaryNS)
		in.Hostmaster = changedName(plan.Hostmaster, state.Hostmaster)
		in.Refresh = changedInt64(plan.Refresh, state.Refresh)
		in.Retry = changedInt64(plan.Retry, state.Retry)
		in.Expire = changedInt64(plan.Expire, state.Expire)
		in.Minimum = changedInt64(plan.Minimum, state.Minimum)
		in.TTL = changedInt64(plan.TTL, state.TTL)
	}
	if in == (client.SOAInput{}) {
		return nil
	}
	return &in
}

func (r *zoneResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_zone"
}

func timerAttribute(description string, minimum int64) schema.Int64Attribute {
	return schema.Int64Attribute{
		Optional:      true,
		Computed:      true,
		Description:   description,
		Validators:    []validator.Int64{int64validator.Between(minimum, maxTTL)},
		PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
	}
}

func (r *zoneResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A DNS zone in a namespace, such as `corp.internal`. Deleting a zone deletes its records.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Zone ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"namespace_id": schema.StringAttribute{
				Required:      true,
				Description:   "Namespace of the zone. Changing it creates a new zone.",
				Validators:    []validator.String{uuidValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:   true,
				CustomType: domainNameType(),
				Description: "Domain name of the zone, such as `corp.internal`, unique in the namespace. Letter case and a trailing dot " +
					"are ignored. Changing it creates a new zone.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 254),
					domainNameValidator{description: "a domain name such as corp.internal", valid: validZoneName},
				},
				PlanModifiers: []planmodifier.String{keepEquivalentName{kind: domainName}, stringplanmodifier.RequiresReplaceIf(
					func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
						resp.RequiresReplace = normalizeDomainName(req.PlanValue.ValueString()) != normalizeDomainName(req.StateValue.ValueString())
					}, "Changing the zone name creates a new zone.", "Changing the zone name creates a new zone.")},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Free-form description.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(255)},
			},
			"soa": schema.SingleNestedAttribute{
				Optional: true,
				Computed: true,
				Description: "SOA record settings. Fields you leave out keep Valgrid's defaults (`ns1.<zone>`, `hostmaster.<zone>`). " +
					"The serial is managed by Valgrid.",
				PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Attributes: map[string]schema.Attribute{
					"primary_ns": schema.StringAttribute{
						Optional:      true,
						Computed:      true,
						CustomType:    domainNameType(),
						Description:   "Primary name server.",
						Validators:    []validator.String{domainNameValidator{description: "a host name", valid: validZoneName}},
						PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), keepEquivalentName{kind: domainName}},
					},
					"hostmaster": schema.StringAttribute{
						Optional:      true,
						Computed:      true,
						CustomType:    domainNameType(),
						Description:   "Hostmaster mailbox in DNS form, such as `hostmaster.corp.internal`.",
						Validators:    []validator.String{domainNameValidator{description: "a mailbox in DNS form", valid: validHostmaster}},
						PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), keepEquivalentName{kind: domainName}},
					},
					"refresh": timerAttribute("Refresh interval in seconds.", 1),
					"retry":   timerAttribute("Retry interval in seconds.", 1),
					"expire":  timerAttribute("Expire time in seconds.", 1),
					"minimum": timerAttribute("Negative caching TTL in seconds.", 0),
					"ttl":     timerAttribute("TTL of the SOA record in seconds.", 0),
				},
			},
		},
	}
}

func (r *zoneResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan zoneModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.ZoneCreate{
		NamespaceID: plan.NamespaceID.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
	}
	soa, ok, diags := soaFromObject(ctx, plan.SOA)
	resp.Diagnostics.Append(diags...)
	if ok {
		in.SOA = soaInput(soa, nil)
	}
	zone, err := r.client.CreateZone(ctx, in)
	if err != nil {
		apiError(&resp.Diagnostics, "create zone", err)
		return
	}
	resp.Diagnostics.Append(plan.fill(zone)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *zoneResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state zoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	zone, err := r.client.GetZone(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read zone", err)
		return
	}
	resp.Diagnostics.Append(state.fill(zone)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *zoneResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state zoneModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.ZoneUpdate{Description: changedString(plan.Description, state.Description)}
	planSOA, planOK, diags := soaFromObject(ctx, plan.SOA)
	resp.Diagnostics.Append(diags...)
	stateSOA, stateOK, diags := soaFromObject(ctx, state.SOA)
	resp.Diagnostics.Append(diags...)
	if planOK {
		if stateOK {
			in.SOA = soaInput(planSOA, &stateSOA)
		} else {
			in.SOA = soaInput(planSOA, nil)
		}
	}
	zone, err := r.client.UpdateZone(ctx, state.ID.ValueString(), in)
	if err != nil {
		apiError(&resp.Diagnostics, "update zone", err)
		return
	}
	resp.Diagnostics.Append(plan.fill(zone)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *zoneResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state zoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteZone(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete zone", err)
	}
}

func (r *zoneResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
