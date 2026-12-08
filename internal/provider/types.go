package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// nameKind says how a name is compared: the API stores some names in a
// normal form, and a configuration spelled differently must not show a diff.
type nameKind int

const (
	// domainName names (zones, SOA names) are compared ignoring case and a
	// trailing dot.
	domainName nameKind = iota
	// rrsetName names are relative to the zone, where "" is "@".
	rrsetName
)

func (k nameKind) normalize(value string) string {
	switch k {
	case rrsetName:
		return normalizeRRSetName(value)
	default:
		return normalizeDomainName(value)
	}
}

var (
	_ basetypes.StringTypable                    = nameType{}
	_ basetypes.StringValuableWithSemanticEquals = nameValue{}
)

// nameType is a string attribute type whose values are equal when their
// normal forms are equal.
type nameType struct {
	basetypes.StringType
	kind nameKind
}

func (t nameType) Equal(o attr.Type) bool {
	other, ok := o.(nameType)
	return ok && other.kind == t.kind
}

func (t nameType) String() string {
	return fmt.Sprintf("provider.nameType[%d]", t.kind)
}

func (t nameType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return nameValue{StringValue: in, kind: t.kind}, nil
}

func (t nameType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	value, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := value.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", value)
	}
	return nameValue{StringValue: stringValue, kind: t.kind}, nil
}

func (t nameType) ValueType(context.Context) attr.Value {
	return nameValue{kind: t.kind}
}

// nameValue is a value of nameType.
type nameValue struct {
	basetypes.StringValue
	kind nameKind
}

func (v nameValue) Type(context.Context) attr.Type {
	return nameType{kind: v.kind}
}

func (v nameValue) Equal(o attr.Value) bool {
	other, ok := o.(nameValue)
	return ok && other.kind == v.kind && v.StringValue.Equal(other.StringValue)
}

func (v nameValue) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	newValue, ok := newValuable.(nameValue)
	if !ok || v.IsNull() || v.IsUnknown() || newValue.IsNull() || newValue.IsUnknown() {
		return false, nil
	}
	return v.kind.normalize(v.ValueString()) == v.kind.normalize(newValue.ValueString()), nil
}

func newName(kind nameKind, value string) nameValue {
	return nameValue{StringValue: basetypes.NewStringValue(value), kind: kind}
}

// Constructors used in schemas and models.

func domainNameType() nameType { return nameType{kind: domainName} }
func rrsetNameType() nameType  { return nameType{kind: rrsetName} }
