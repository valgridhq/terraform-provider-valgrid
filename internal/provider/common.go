package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

// resourceBase holds the client every resource and data source uses.
type resourceBase struct {
	client *client.Client
}

func (b *resourceBase) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	b.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

type dataSourceBase struct {
	client *client.Client
}

func (b *dataSourceBase) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	b.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// uuidValidator checks that a string is a UUID, such as an ID from another
// resource.
func uuidValidator() validator.String {
	return stringvalidator.RegexMatches(uuidPattern, "must be a UUID, such as the id of another Valgrid resource")
}

// trimmedValidator refuses surrounding whitespace, which the API would
// remove and Terraform would then show as a change on every plan.
func trimmedValidator() validator.String {
	return stringvalidator.RegexMatches(regexp.MustCompile(`^(\S(.*\S)?)?$`), "must not start or end with whitespace")
}

// stringPointer returns a pointer to the value of s, or nil when s is null or
// unknown.
func stringPointer(s interface {
	IsNull() bool
	IsUnknown() bool
	ValueString() string
}) *string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	value := s.ValueString()
	return &value
}

// changedString returns a pointer to the planned value when it differs from
// the state, for PATCH bodies that send only what changed.
func changedString(plan, state types.String) *string {
	if plan.IsUnknown() || plan.Equal(state) {
		return nil
	}
	return stringPointer(plan)
}

// changedName is changedString for name values, using their normal form.
func changedName(plan, state nameValue) *string {
	if plan.IsUnknown() || plan.IsNull() {
		return nil
	}
	if !state.IsNull() && !state.IsUnknown() && plan.kind.normalize(plan.ValueString()) == state.kind.normalize(state.ValueString()) {
		return nil
	}
	value := plan.ValueString()
	return &value
}
