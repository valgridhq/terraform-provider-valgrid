package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// keepEquivalentName plans no change when the configured name differs from
// the stored one only in spelling, such as letter case or a trailing dot.
type keepEquivalentName struct{ kind nameKind }

func (m keepEquivalentName) Description(context.Context) string {
	return "Ignores changes that only respell the name."
}

func (m keepEquivalentName) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m keepEquivalentName) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if m.kind.normalize(req.PlanValue.ValueString()) == m.kind.normalize(req.StateValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}

// keepEquivalentRecords plans no change when the configured records are the
// stored ones spelled differently, such as 2001:DB8::1 for 2001:db8::1.
type keepEquivalentRecords struct{}

func (keepEquivalentRecords) Description(context.Context) string {
	return "Ignores changes that only respell records."
}

func (m keepEquivalentRecords) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepEquivalentRecords) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() || req.PlanValue.Equal(req.StateValue) {
		return
	}
	var recordType types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("type"), &recordType)...)
	var planned, stored []types.String
	resp.Diagnostics.Append(req.PlanValue.ElementsAs(ctx, &planned, false)...)
	resp.Diagnostics.Append(req.StateValue.ElementsAs(ctx, &stored, false)...)
	if resp.Diagnostics.HasError() || recordType.IsUnknown() || len(planned) != len(stored) {
		return
	}
	canonicalSet := func(values []types.String) (map[string]bool, bool) {
		set := make(map[string]bool, len(values))
		for _, value := range values {
			if value.IsUnknown() || value.IsNull() {
				return nil, false
			}
			canonical, ok := canonicalRecord(recordType.ValueString(), value.ValueString())
			if !ok {
				return nil, false
			}
			set[canonical] = true
		}
		return set, true
	}
	plannedSet, ok := canonicalSet(planned)
	if !ok {
		return
	}
	storedSet, ok := canonicalSet(stored)
	if !ok || len(plannedSet) != len(storedSet) {
		return
	}
	for canonical := range plannedSet {
		if !storedSet[canonical] {
			return
		}
	}
	resp.PlanValue = req.StateValue
}
