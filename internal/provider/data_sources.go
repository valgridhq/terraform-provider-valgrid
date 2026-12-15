package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

// exactlyOne requires exactly one of the named lookup attributes.
func exactlyOne(names ...string) []datasource.ConfigValidator {
	expressions := make([]path.Expression, 0, len(names))
	for _, name := range names {
		expressions = append(expressions, path.MatchRoot(name))
	}
	return []datasource.ConfigValidator{datasourcevalidator.ExactlyOneOf(expressions...)}
}

func idAttribute(what string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:    true,
		Computed:    true,
		Description: what + " ID. Set either this or the name.",
		Validators:  []validator.String{uuidValidator()},
	}
}

// findByName returns the one item whose name equals name ignoring case, as
// the API keeps names unique that way.
func findByName[T any](items []T, name string, nameOf func(T) string) (T, bool) {
	for _, item := range items {
		if strings.EqualFold(nameOf(item), strings.TrimSpace(name)) {
			return item, true
		}
	}
	var zero T
	return zero, false
}

// --- valgrid_namespace

func newNamespaceDataSource() datasource.DataSource { return &namespaceDataSource{} }

type namespaceDataSource struct{ dataSourceBase }

type namespaceDataModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	Description   types.String `tfsdk:"description"`
	ConfigVersion types.Int64  `tfsdk:"config_version"`
}

func (d *namespaceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_namespace"
}

func (d *namespaceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a namespace by name or ID, such as the Default namespace every tenant has.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("Namespace"),
			"name": schema.StringAttribute{
				Optional: true, Computed: true,
				Description: "Namespace name, matched ignoring case. Set either this or `id`.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description":    schema.StringAttribute{Computed: true, Description: "Description."},
			"config_version": schema.Int64Attribute{Computed: true, Description: "Current configuration version; it grows with every DNS change in the namespace."},
		},
	}
}

func (d *namespaceDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return exactlyOne("id", "name")
}

func (d *namespaceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config namespaceDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var ns *client.Namespace
	if !config.ID.IsNull() {
		var err error
		ns, err = d.client.GetNamespace(ctx, config.ID.ValueString())
		if err != nil {
			apiError(&resp.Diagnostics, "read namespace", err)
			return
		}
	} else {
		all, err := d.client.ListNamespaces(ctx)
		if err != nil {
			apiError(&resp.Diagnostics, "list namespaces", err)
			return
		}
		found, ok := findByName(all, config.Name.ValueString(), func(n client.Namespace) string { return n.Name })
		if !ok {
			resp.Diagnostics.AddError("Namespace not found", fmt.Sprintf("No namespace is named %q.", config.Name.ValueString()))
			return
		}
		ns = &found
	}
	state := namespaceDataModel{
		ID:            types.StringValue(ns.ID),
		Name:          types.StringValue(ns.Name),
		Description:   types.StringValue(ns.Description),
		ConfigVersion: types.Int64Value(ns.ConfigVersion),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// --- valgrid_team

func newTeamDataSource() datasource.DataSource { return &teamDataSource{} }

type teamDataSource struct{ dataSourceBase }

func (d *teamDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team"
}

func (d *teamDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a team by name or ID, such as the Default team every tenant has.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("Team"),
			"name": schema.StringAttribute{
				Optional: true, Computed: true,
				Description: "Team name, matched ignoring case. Set either this or `id`.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"email": schema.StringAttribute{Computed: true, Description: "Contact email address; empty when not set."},
		},
	}
}

func (d *teamDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return exactlyOne("id", "name")
}

func (d *teamDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config teamModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var team *client.Team
	if !config.ID.IsNull() {
		var err error
		team, err = d.client.GetTeam(ctx, config.ID.ValueString())
		if err != nil {
			apiError(&resp.Diagnostics, "read team", err)
			return
		}
	} else {
		all, err := d.client.ListTeams(ctx)
		if err != nil {
			apiError(&resp.Diagnostics, "list teams", err)
			return
		}
		found, ok := findByName(all, config.Name.ValueString(), func(t client.Team) string { return t.Name })
		if !ok {
			resp.Diagnostics.AddError("Team not found", fmt.Sprintf("No team is named %q.", config.Name.ValueString()))
			return
		}
		team = &found
	}
	var state teamModel
	state.fill(team)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// --- valgrid_user

func newUserDataSource() datasource.DataSource { return &userDataSource{} }

type userDataSource struct{ dataSourceBase }

func (d *userDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (d *userDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a user by email address or ID.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("User"),
			"email": schema.StringAttribute{
				Optional: true, Computed: true,
				Description: "Email address, matched ignoring case. Set either this or `id`.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"first_name": schema.StringAttribute{Computed: true, Description: "First name."},
			"last_name":  schema.StringAttribute{Computed: true, Description: "Last name."},
			"team_id":    schema.StringAttribute{Computed: true, Description: "Team of the user."},
			"role":       schema.StringAttribute{Computed: true, Description: "`owner`, `admin` or `operator`."},
			"avatar_url": schema.StringAttribute{Computed: true, Description: "URL of the user's picture; empty when not set."},
		},
	}
}

func (d *userDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return exactlyOne("id", "email")
}

func (d *userDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config userModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var user *client.User
	if !config.ID.IsNull() {
		var err error
		user, err = d.client.GetUser(ctx, config.ID.ValueString())
		if err != nil {
			apiError(&resp.Diagnostics, "read user", err)
			return
		}
	} else {
		all, err := d.client.ListUsers(ctx)
		if err != nil {
			apiError(&resp.Diagnostics, "list users", err)
			return
		}
		found, ok := findByName(all, config.Email.ValueString(), func(u client.User) string { return u.Email })
		if !ok {
			resp.Diagnostics.AddError("User not found", fmt.Sprintf("No user has the email address %q.", config.Email.ValueString()))
			return
		}
		user = &found
	}
	var state userModel
	state.fill(user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// --- valgrid_zone

func newZoneDataSource() datasource.DataSource { return &zoneDataSource{} }

type zoneDataSource struct{ dataSourceBase }

func (d *zoneDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_zone"
}

func (d *zoneDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a zone by ID, or by name in a namespace.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("Zone"),
			"namespace_id": schema.StringAttribute{
				Optional: true, Computed: true,
				Description: "Namespace to look in when looking up by name.",
				Validators:  []validator.String{uuidValidator()},
			},
			"name": schema.StringAttribute{
				Optional: true, Computed: true,
				CustomType:  domainNameType(),
				Description: "Zone name, such as `corp.internal`. Set either this (with `namespace_id`) or `id`.",
				Validators:  []validator.String{domainNameValidator{description: "a domain name such as corp.internal", valid: validZoneName}},
			},
			"description": schema.StringAttribute{Computed: true, Description: "Description."},
			"soa": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "SOA record settings.",
				Attributes: map[string]schema.Attribute{
					"primary_ns": schema.StringAttribute{Computed: true, CustomType: domainNameType(), Description: "Primary name server."},
					"hostmaster": schema.StringAttribute{Computed: true, CustomType: domainNameType(), Description: "Hostmaster mailbox in DNS form."},
					"refresh":    schema.Int64Attribute{Computed: true, Description: "Refresh interval in seconds."},
					"retry":      schema.Int64Attribute{Computed: true, Description: "Retry interval in seconds."},
					"expire":     schema.Int64Attribute{Computed: true, Description: "Expire time in seconds."},
					"minimum":    schema.Int64Attribute{Computed: true, Description: "Negative caching TTL in seconds."},
					"ttl":        schema.Int64Attribute{Computed: true, Description: "TTL of the SOA record in seconds."},
				},
			},
		},
	}
}

func (d *zoneDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return append(exactlyOne("id", "name"), datasourcevalidator.RequiredTogether(path.MatchRoot("name"), path.MatchRoot("namespace_id")))
}

func (d *zoneDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config zoneModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var zone *client.Zone
	if !config.ID.IsNull() {
		var err error
		zone, err = d.client.GetZone(ctx, config.ID.ValueString())
		if err != nil {
			apiError(&resp.Diagnostics, "read zone", err)
			return
		}
	} else {
		name := normalizeDomainName(config.Name.ValueString())
		zones, err := d.client.ListZones(ctx, config.NamespaceID.ValueString(), name)
		if err != nil {
			apiError(&resp.Diagnostics, "list zones", err)
			return
		}
		if len(zones) != 1 {
			resp.Diagnostics.AddError("Zone not found", fmt.Sprintf("Namespace %s has no zone named %q.", config.NamespaceID.ValueString(), name))
			return
		}
		zone = &zones[0]
	}
	var state zoneModel
	resp.Diagnostics.Append(state.fill(zone)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// --- valgrid_rrset

func newRRSetDataSource() datasource.DataSource { return &rrsetDataSource{} }

type rrsetDataSource struct{ dataSourceBase }

func (d *rrsetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rrset"
}

func (d *rrsetDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the records of one name and type in a zone.",
		Attributes: map[string]schema.Attribute{
			"id":      schema.StringAttribute{Computed: true, Description: "RRSet ID."},
			"zone_id": schema.StringAttribute{Required: true, Description: "Zone of the records.", Validators: []validator.String{uuidValidator()}},
			"name": schema.StringAttribute{
				Required: true, CustomType: rrsetNameType(),
				Description: "Name relative to the zone, such as `www`; `@` is the apex.",
				Validators:  []validator.String{domainNameValidator{description: "a name relative to the zone, such as www or @", valid: validRRSetName}},
			},
			"type": schema.StringAttribute{
				Required: true, Description: "Record type, such as `A`.",
				Validators: []validator.String{stringvalidator.OneOf(recordTypes...)},
			},
			"ttl":     schema.Int64Attribute{Computed: true, Description: "Time to live in seconds."},
			"records": schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Enabled records, in Valgrid's canonical form."},
		},
	}
}

func (d *rrsetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config rrsetModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := normalizeRRSetName(config.Name.ValueString())
	rrsets, err := d.client.ListRRSets(ctx, config.ZoneID.ValueString(), name, config.Type.ValueString())
	if err != nil {
		apiError(&resp.Diagnostics, "list RRSets", err)
		return
	}
	if len(rrsets) != 1 {
		resp.Diagnostics.AddError("Records not found", fmt.Sprintf("Zone %s has no %s records named %q.",
			config.ZoneID.ValueString(), config.Type.ValueString(), name))
		return
	}
	state := config
	resp.Diagnostics.Append(state.fill(ctx, &rrsets[0], nil)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
