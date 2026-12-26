package provider

import (
	"context"
	"net/netip"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = (*checkResource)(nil)
	_ resource.ResourceWithImportState    = (*checkResource)(nil)
	_ resource.ResourceWithValidateConfig = (*checkResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*checkResource)(nil)
)

const maxCheckPathLength = 1024

func newCheckResource() resource.Resource { return &checkResource{} }

type checkResource struct{ resourceBase }

type checkModel struct {
	ID              types.String `tfsdk:"id"`
	NamespaceID     types.String `tfsdk:"namespace_id"`
	Name            types.String `tfsdk:"name"`
	Hostname        nameValue    `tfsdk:"hostname"`
	Kind            types.String `tfsdk:"kind"`
	Port            types.Int64  `tfsdk:"port"`
	Path            types.String `tfsdk:"path"`
	SkipTLSVerify   types.Bool   `tfsdk:"skip_tls_verify"`
	IntervalSeconds types.Int64  `tfsdk:"interval_seconds"`
	AgentIDs        types.Set    `tfsdk:"agent_ids"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	Failover        types.Object `tfsdk:"failover"`
}

// checkFailoverModel is the failover block; it is null when failover is off.
type checkFailoverModel struct {
	Mode          types.String `tfsdk:"mode"`
	BackupAddress types.String `tfsdk:"backup_address"`
	SwitchBack    types.String `tfsdk:"switch_back"`
}

var checkFailoverTypes = map[string]attr.Type{"mode": types.StringType, "backup_address": types.StringType, "switch_back": types.StringType}

func newCheckFailover(failover client.CheckFailover) types.Object {
	if failover.Mode == "" || failover.Mode == "off" {
		return types.ObjectNull(checkFailoverTypes)
	}
	backup := types.StringNull()
	if failover.BackupAddress != "" {
		backup = types.StringValue(failover.BackupAddress)
	}
	return types.ObjectValueMust(checkFailoverTypes, map[string]attr.Value{
		"mode": types.StringValue(failover.Mode), "backup_address": backup, "switch_back": types.StringValue(failover.SwitchBack),
	})
}

// failoverInput is what the API gets for a planned failover block.
func failoverInput(ctx context.Context, planned types.Object, diags *diag.Diagnostics) *client.CheckFailover {
	if planned.IsNull() {
		return &client.CheckFailover{Mode: "off"}
	}
	var failover checkFailoverModel
	diags.Append(planned.As(ctx, &failover, basetypes.ObjectAsOptions{})...)
	return &client.CheckFailover{Mode: failover.Mode.ValueString(), BackupAddress: failover.BackupAddress.ValueString(), SwitchBack: failover.SwitchBack.ValueString()}
}

func (m *checkModel) fill(check *client.Check) {
	m.ID = types.StringValue(check.ID)
	m.NamespaceID = types.StringValue(check.NamespaceID)
	m.Name = types.StringValue(check.Name)
	m.Hostname = newName(domainName, check.Hostname)
	m.Kind = types.StringValue(check.Kind)
	m.Port = types.Int64Null()
	if check.Port != 0 {
		m.Port = types.Int64Value(check.Port)
	}
	m.Path = types.StringNull()
	if check.Path != "" {
		m.Path = types.StringValue(check.Path)
	}
	m.SkipTLSVerify = types.BoolValue(check.SkipTLSVerify)
	m.IntervalSeconds = types.Int64Value(check.IntervalSeconds)
	ids := make([]attr.Value, 0, len(check.AgentIDs))
	for _, id := range check.AgentIDs {
		ids = append(ids, types.StringValue(id))
	}
	m.AgentIDs = types.SetValueMust(types.StringType, ids)
	m.Enabled = types.BoolValue(check.Enabled)
	m.Failover = newCheckFailover(check.Failover)
}

// canonicalAddress reports whether text is an IP address as the API writes it.
func canonicalAddress(text string) bool {
	address, err := netip.ParseAddr(text)
	return err == nil && address.Zone() == "" && !address.Is4In6() && address.String() == text
}

// canonicalBackup reports whether text is an IP address or a full hostname as
// the API writes it.
func canonicalBackup(text string) bool {
	dot := strings.LastIndexByte(text, '.')
	hostname := dot > 0 && text == normalizeDomainName(text) && isDomainName(text, true) && strings.Trim(text[dot+1:], "0123456789") != ""
	return hostname || canonicalAddress(text)
}

// webCheck reports whether a check of the kind requests a page.
func webCheck(kind string) bool { return kind == "http" || kind == "https" }

// defaultCheckPort is the port of a check that doesn't set one: null for a
// dns check, which has none.
func defaultCheckPort(kind string) types.Int64 {
	switch kind {
	case "http":
		return types.Int64Value(80)
	case "https":
		return types.Int64Value(443)
	}
	return types.Int64Null()
}

// defaultCheckPath is the path of a check that doesn't set one: null for a
// check that doesn't request a page.
func defaultCheckPath(kind string) types.String {
	if webCheck(kind) {
		return types.StringValue("/")
	}
	return types.StringNull()
}

// validCheckPath reports whether path is one the API stores as it is.
func validCheckPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, " #") || len(path) > maxCheckPathLength {
		return false
	}
	parsed, err := url.ParseRequestURI(path)
	return err == nil && parsed.RequestURI() == path
}

func (r *checkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_check"
}

func (r *checkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Checks from inside your network that an internal name works. The namespace's agents look the name up and, " +
			"unless the kind is `dns`, connect to what it points to. When a check fails, owners, admins and alert channels " +
			"get an alert. Agents run checks from version 1.1.0.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Check ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"namespace_id": schema.StringAttribute{
				Required:      true,
				Description:   "Namespace whose agents run the check. Changing it creates a new check.",
				Validators:    []validator.String{uuidValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Check name, such as `Payroll`. Unique in the namespace, ignoring letter case.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 255), trimmedValidator()},
			},
			"hostname": schema.StringAttribute{
				Required:    true,
				CustomType:  domainNameType(),
				Description: "Full name to check, such as `payroll.corp.internal`. It must be in a zone of the namespace.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 254),
					trimmedValidator(),
				},
				PlanModifiers: []planmodifier.String{keepEquivalentName{kind: domainName}},
			},
			"kind": schema.StringAttribute{
				Required: true,
				Description: "What must work: `dns` (the name has an address), `tcp` (a port accepts connections), `http` or `https` " +
					"(a page answers with a 2xx or 3xx status).",
				Validators: []validator.String{stringvalidator.OneOf("dns", "tcp", "http", "https")},
			},
			"port": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Port to connect to. Required for `tcp`; defaults to 80 for `http` and 443 for `https`. Not used by `dns`.",
				Validators:  []validator.Int64{int64validator.Between(1, 65535)},
			},
			"path": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Page to request, for `http` and `https`, such as `/healthz`. Defaults to `/`.",
				Validators: []validator.String{domainNameValidator{
					description: "a path that starts with a single /, percent-encoded and without a #fragment, such as /healthz",
					valid:       validCheckPath,
				}},
			},
			"skip_tls_verify": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Accept any certificate, such as a self-signed one. Only for `https`. Defaults to false.",
			},
			"interval_seconds": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				Description:   "Seconds between checks, 60 to 3600; at least 300 on the Duo plan. Defaults to the shortest your plan allows.",
				Validators:    []validator.Int64{int64validator.Between(60, 3600)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"agent_ids": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				Description: "Agents of the namespace that run the check. Empty (the default) means every agent.",
				Validators:  []validator.Set{setvalidator.SizeAtMost(100), setvalidator.ValueStringsAre(uuidValidator())},
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether agents run the check. False pauses it. Defaults to true.",
			},
			"failover": schema.SingleNestedAttribute{
				Optional: true,
				Description: "DNS failover: changes what the name answers with while its addresses fail. Your records stay as they are. " +
					"Without it, a failing check only alerts. It needs a `tcp`, `http` or `https` check, the Pro plan or above, and a name with A or AAAA " +
					"records, so let the check depend on their `valgrid_rrset`. The token needs `zone:write` too.",
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						Required: true,
						Description: "`leave_out` leaves the addresses that fail out of the answer, for a name with two or more. " +
							"`backup` answers with `backup_address` while every address of the name fails.",
						Validators: []validator.String{stringvalidator.OneOf("leave_out", "backup")},
					},
					"backup_address": schema.StringAttribute{
						Optional: true,
						Description: "IP address or full hostname to answer with. Required for `backup`. With a hostname the name answers with a CNAME " +
							"to it, so it can't be a zone's own name or have records other than A and AAAA.",
						Validators: []validator.String{domainNameValidator{
							description: "an IP address in its shortest form, such as 10.30.4.17 or fd00::17, or a full hostname in lower case without a trailing dot, such as app2.corp.internal",
							valid:       canonicalBackup,
						}},
					},
					"switch_back": schema.StringAttribute{
						Optional: true,
						Computed: true,
						Default:  stringdefault.StaticString("after_5_checks"),
						Description: "When the name goes back to its own addresses once they work again: `after_5_checks` (the default), " +
							"`after_15_minutes`, `after_1_hour`, or `never` until someone does it.",
						Validators: []validator.String{stringvalidator.OneOf("after_5_checks", "after_15_minutes", "after_1_hour", "never")},
					},
				},
			},
		},
	}
}

func (r *checkResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config checkModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Kind.IsUnknown() || config.Kind.IsNull() {
		return
	}
	kind := config.Kind.ValueString()
	if kind == "tcp" && config.Port.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("port"), "Missing port", "A tcp check needs port.")
	}
	if kind == "dns" && !config.Port.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("port"), "Unexpected port", "A dns check has no port.")
	}
	if !webCheck(kind) && !config.Path.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("path"), "Unexpected path", "Only an http or https check has path.")
	}
	if kind != "https" && config.SkipTLSVerify.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("skip_tls_verify"), "Unexpected skip_tls_verify", "Only an https check has skip_tls_verify.")
	}
	if config.Failover.IsNull() || config.Failover.IsUnknown() {
		return
	}
	var failover checkFailoverModel
	resp.Diagnostics.Append(config.Failover.As(ctx, &failover, basetypes.ObjectAsOptions{})...)
	if kind == "dns" {
		resp.Diagnostics.AddAttributeError(path.Root("failover"), "Unexpected failover", "A dns check connects to no address, so it can't have failover.")
	}
	backup := path.Root("failover").AtName("backup_address")
	switch {
	case failover.Mode.ValueString() == "backup" && failover.BackupAddress.IsNull():
		resp.Diagnostics.AddAttributeError(backup, "Missing backup_address", "The mode backup needs backup_address.")
	case failover.Mode.ValueString() == "leave_out" && !failover.BackupAddress.IsNull():
		resp.Diagnostics.AddAttributeError(backup, "Unexpected backup_address", "Only the mode backup has backup_address.")
	}
}

// ModifyPlan plans the kind's own port and path when the configuration
// doesn't set them, so changing the kind or removing them shows the values
// the check will have.
func (r *checkResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // being deleted
	}
	var config checkModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	port, checkPath := types.Int64Unknown(), types.StringUnknown()
	if !config.Kind.IsUnknown() {
		port, checkPath = defaultCheckPort(config.Kind.ValueString()), defaultCheckPath(config.Kind.ValueString())
	}
	if config.Port.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("port"), port)...)
	}
	if config.Path.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("path"), checkPath)...)
	}
}

func (r *checkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan checkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var agentIDs []string
	resp.Diagnostics.Append(plan.AgentIDs.ElementsAs(ctx, &agentIDs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var failover *client.CheckFailover
	if !plan.Failover.IsNull() {
		failover = failoverInput(ctx, plan.Failover, &resp.Diagnostics)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	check, err := r.client.CreateCheck(ctx, client.CheckInput{
		Failover:        failover,
		NamespaceID:     stringPointer(plan.NamespaceID),
		Name:            stringPointer(plan.Name),
		Hostname:        stringPointer(plan.Hostname),
		Kind:            stringPointer(plan.Kind),
		Port:            int64Pointer(plan.Port),
		Path:            stringPointer(plan.Path),
		SkipTLSVerify:   plan.SkipTLSVerify.ValueBoolPointer(),
		IntervalSeconds: int64Pointer(plan.IntervalSeconds),
		AgentIDs:        &agentIDs,
		Enabled:         plan.Enabled.ValueBoolPointer(),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create check", err)
		return
	}
	plan.fill(check)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *checkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state checkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	check, err := r.client.GetCheck(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		apiError(&resp.Diagnostics, "read check", err)
		return
	}
	state.fill(check)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *checkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state checkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.CheckInput{
		Name:            changedString(plan.Name, state.Name),
		Hostname:        changedName(plan.Hostname, state.Hostname),
		Kind:            changedString(plan.Kind, state.Kind),
		IntervalSeconds: changedInt64(plan.IntervalSeconds, state.IntervalSeconds),
	}
	// Another kind brings its own port, path and certificate check, so send
	// the planned ones with it.
	kindChanged := in.Kind != nil
	if kindChanged || !plan.Port.Equal(state.Port) {
		in.Port = int64Pointer(plan.Port)
	}
	if kindChanged || !plan.Path.Equal(state.Path) {
		in.Path = stringPointer(plan.Path)
	}
	if kindChanged || !plan.SkipTLSVerify.Equal(state.SkipTLSVerify) {
		in.SkipTLSVerify = plan.SkipTLSVerify.ValueBoolPointer()
	}
	if !plan.AgentIDs.Equal(state.AgentIDs) {
		agentIDs := []string{}
		resp.Diagnostics.Append(plan.AgentIDs.ElementsAs(ctx, &agentIDs, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		in.AgentIDs = &agentIDs
	}
	if !plan.Enabled.Equal(state.Enabled) {
		in.Enabled = plan.Enabled.ValueBoolPointer()
	}
	if !plan.Failover.Equal(state.Failover) {
		in.Failover = failoverInput(ctx, plan.Failover, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	check, err := r.client.UpdateCheck(ctx, state.ID.ValueString(), in)
	if err != nil {
		apiError(&resp.Diagnostics, "update check", err)
		return
	}
	plan.fill(check)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *checkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state checkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteCheck(ctx, state.ID.ValueString()); err != nil {
		apiError(&resp.Diagnostics, "delete check", err)
	}
}

func (r *checkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
