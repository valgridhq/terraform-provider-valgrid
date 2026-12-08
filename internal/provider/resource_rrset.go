package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = (*rrsetResource)(nil)
	_ resource.ResourceWithImportState    = (*rrsetResource)(nil)
	_ resource.ResourceWithValidateConfig = (*rrsetResource)(nil)
)

func newRRSetResource() resource.Resource { return &rrsetResource{} }

type rrsetResource struct{ resourceBase }

type rrsetModel struct {
	ID      types.String `tfsdk:"id"`
	ZoneID  types.String `tfsdk:"zone_id"`
	Name    nameValue    `tfsdk:"name"`
	Type    types.String `tfsdk:"type"`
	TTL     types.Int64  `tfsdk:"ttl"`
	Records types.Set    `tfsdk:"records"`
}

// fill copies rrset into the model. Records keep the spelling of known (the
// configured or stored values) when it means the same record, so equivalent
// spellings such as 2001:DB8::1 and 2001:db8::1 never show a diff. Disabled
// records are left out; they show as a diff until enabled again.
func (m *rrsetModel) fill(ctx context.Context, rrset *client.RRSet, known []string) diag.Diagnostics {
	m.ID = types.StringValue(rrset.ID)
	m.ZoneID = types.StringValue(rrset.ZoneID)
	m.Name = newName(rrsetName, rrset.Name)
	m.Type = types.StringValue(rrset.Type)
	m.TTL = types.Int64Value(rrset.TTL)
	records := reconcileRecords(rrset.Type, rrset.Records, known)
	var diags diag.Diagnostics
	m.Records, diags = types.SetValueFrom(ctx, types.StringType, records)
	return diags
}

func reconcileRecords(recordType string, records []client.Record, known []string) []string {
	spelling := make(map[string]string, len(known))
	for _, value := range known {
		if canonical, ok := canonicalRecord(recordType, value); ok {
			spelling[canonical] = value
		}
	}
	result := make([]string, 0, len(records))
	for _, record := range records {
		if record.Disabled {
			continue
		}
		if value, ok := spelling[record.Content]; ok {
			result = append(result, value)
		} else {
			result = append(result, record.Content)
		}
	}
	return result
}

func recordsFrom(ctx context.Context, set types.Set) ([]string, diag.Diagnostics) {
	var values []string
	if set.IsNull() || set.IsUnknown() {
		return nil, nil
	}
	diags := set.ElementsAs(ctx, &values, false)
	return values, diags
}

func recordInputs(values []string) []client.Record {
	records := make([]client.Record, 0, len(values))
	for _, value := range values {
		records = append(records, client.Record{Content: value})
	}
	return records
}

func (r *rrsetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rrset"
}

func (r *rrsetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "All records of one name and type in a zone (a resource record set), such as the A records of `www`. " +
			"Terraform manages the whole set: records added outside Terraform are removed on the next apply.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "RRSet ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"zone_id": schema.StringAttribute{
				Required:      true,
				Description:   "Zone of the records. Changing it creates a new RRSet.",
				Validators:    []validator.String{uuidValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Optional:   true,
				Computed:   true,
				CustomType: rrsetNameType(),
				Default:    stringdefault.StaticString(apexName),
				Description: "Name relative to the zone, such as `www` or `_sip._tcp`; `@` (the default) is the zone apex " +
					"and a leading `*` label makes a wildcard. Letter case is ignored. Changing it creates a new RRSet.",
				Validators: []validator.String{domainNameValidator{
					description: `a name relative to the zone, such as www or @, without the zone name or a trailing dot`,
					valid:       validRRSetName,
				}},
				PlanModifiers: []planmodifier.String{keepEquivalentName{kind: rrsetName}, stringplanmodifier.RequiresReplaceIf(
					func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
						resp.RequiresReplace = normalizeRRSetName(req.PlanValue.ValueString()) != normalizeRRSetName(req.StateValue.ValueString())
					}, "Changing the name creates a new RRSet.", "Changing the name creates a new RRSet.")},
			},
			"type": schema.StringAttribute{
				Required:      true,
				Description:   "Record type: one of " + strings.Join(recordTypes, ", ") + ". Changing it creates a new RRSet.",
				Validators:    []validator.String{stringvalidator.OneOf(recordTypes...)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ttl": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(300),
				Description: "Time to live in seconds. Defaults to 300.",
				Validators:  []validator.Int64{int64validator.Between(0, maxTTL)},
			},
			"records": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Record data in zone file format, such as `10.0.0.10` for A, `10 mail.corp.internal.` for MX or " +
					"`v=spf1 -all` for TXT. Target names without a trailing dot are relative to the zone. A CNAME has exactly one record.",
				Validators:    []validator.Set{setvalidator.SizeBetween(1, maxRecordsPerRRSet)},
				PlanModifiers: []planmodifier.Set{keepEquivalentRecords{}},
			},
		},
	}
}

func (r *rrsetResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config rrsetModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Type.IsUnknown() || config.Type.IsNull() || config.Records.IsUnknown() || config.Records.IsNull() {
		return
	}
	recordType := config.Type.ValueString()
	var values []types.String
	resp.Diagnostics.Append(config.Records.ElementsAs(ctx, &values, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	known := 0
	seen := map[string]string{}
	for _, value := range values {
		if value.IsUnknown() || value.IsNull() {
			continue
		}
		known++
		canonical, ok := canonicalRecord(recordType, value.ValueString())
		if !ok {
			resp.Diagnostics.AddAttributeError(path.Root("records"), "Invalid record",
				fmt.Sprintf("%q is not a valid %s record. Example: %s.", value.ValueString(), recordType, recordExample(recordType)))
			continue
		}
		if other, dup := seen[canonical]; dup {
			resp.Diagnostics.AddAttributeError(path.Root("records"), "Duplicate record",
				fmt.Sprintf("%q and %q are the same %s record.", other, value.ValueString(), recordType))
		}
		seen[canonical] = value.ValueString()
	}
	if recordType == "CNAME" && known > 1 {
		resp.Diagnostics.AddAttributeError(path.Root("records"), "Too many CNAME records", "A CNAME RRSet has exactly one record.")
	}
}

func (r *rrsetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan rrsetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	records, diags := recordsFrom(ctx, plan.Records)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	rrset, err := r.client.CreateRRSet(ctx, plan.ZoneID.ValueString(), client.RRSetCreate{
		Name:    plan.Name.ValueString(),
		Type:    plan.Type.ValueString(),
		TTL:     plan.TTL.ValueInt64(),
		Records: recordInputs(records),
	})
	if err != nil {
		apiError(&resp.Diagnostics, fmt.Sprintf("create %s records for %q", plan.Type.ValueString(), plan.Name.ValueString()), err)
		return
	}
	resp.Diagnostics.Append(plan.fill(ctx, rrset, records)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *rrsetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state rrsetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	known, diags := recordsFrom(ctx, state.Records)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	rrset, err := r.client.GetRRSet(ctx, state.ZoneID.ValueString(), state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read RRSet", err)
		return
	}
	resp.Diagnostics.Append(state.fill(ctx, rrset, known)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *rrsetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state rrsetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	records, diags := recordsFrom(ctx, plan.Records)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.RRSetUpdate{TTL: changedInt64(plan.TTL, state.TTL)}
	if !plan.Records.Equal(state.Records) {
		in.Records = recordInputs(records)
	}
	rrset, err := r.client.UpdateRRSet(ctx, state.ZoneID.ValueString(), state.ID.ValueString(), in)
	if err != nil {
		apiError(&resp.Diagnostics, fmt.Sprintf("update %s records for %q", state.Type.ValueString(), state.Name.ValueString()), err)
		return
	}
	resp.Diagnostics.Append(plan.fill(ctx, rrset, records)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *rrsetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state rrsetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRRSet(ctx, state.ZoneID.ValueString(), state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete RRSet", err)
	}
}

// ImportState accepts <zone_id>/<name>/<type>, such as
// 0193…/www/A, or <zone_id>/<rrset_id>.
func (r *rrsetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	const usage = "Use <zone_id>/<name>/<type>, such as 0193b7e4-…/www/A (@ is the apex), or <zone_id>/<rrset_id>."
	if len(parts) < 2 || len(parts) > 3 || !uuidPattern.MatchString(parts[0]) {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("%q is not an RRSet import ID. %s", req.ID, usage))
		return
	}
	zoneID := parts[0]
	rrsetID := parts[1]
	if len(parts) == 3 {
		name, recordType := normalizeRRSetName(parts[1]), strings.ToUpper(parts[2])
		if r.client == nil {
			resp.Diagnostics.AddError("Provider not configured", "The provider must be configured to import by name and type.")
			return
		}
		rrsets, err := r.client.ListRRSets(ctx, zoneID, name, recordType)
		if err != nil {
			apiError(&resp.Diagnostics, "find RRSet to import", err)
			return
		}
		if len(rrsets) != 1 {
			resp.Diagnostics.AddError("RRSet not found", fmt.Sprintf("Zone %s has no %s records named %q.", zoneID, recordType, name))
			return
		}
		rrsetID = rrsets[0].ID
	} else if !uuidPattern.MatchString(rrsetID) {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("%q is not an RRSet import ID. %s", req.ID, usage))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("zone_id"), zoneID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), rrsetID)...)
}
