package qovery

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

type EnvironmentIsolationAllowedTrafficSources struct {
	Id            types.String `tfsdk:"id"`
	EnvironmentId types.String `tfsdk:"environment_id"`
	Sources       types.Set    `tfsdk:"sources"`
}

var allowedTrafficSourceObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"kind": types.StringType,
		"id":   types.StringType,
	},
}

type allowedTrafficSourceModel struct {
	Kind types.String `tfsdk:"kind"`
	ID   types.String `tfsdk:"id"`
}

func convertDomainToEnvironmentIsolationAllowedTrafficSources(environmentID string, list *environment.AllowedTrafficSources) EnvironmentIsolationAllowedTrafficSources {
	return EnvironmentIsolationAllowedTrafficSources{
		Id:            FromString(environmentID),
		EnvironmentId: FromString(environmentID),
		Sources:       fromAllowedTrafficSources(list.Sources),
	}
}

// fromAllowedTrafficSources returns the sources as a set, empty when there are none.
func fromAllowedTrafficSources(sources []environment.AllowedTrafficSource) types.Set {
	elements := make([]attr.Value, 0, len(sources))
	for _, s := range sources {
		elements = append(elements, allowedTrafficSourceValue(s))
	}
	return types.SetValueMust(allowedTrafficSourceObjectType, elements)
}

func allowedTrafficSourceValue(s environment.AllowedTrafficSource) types.Object {
	return types.ObjectValueMust(allowedTrafficSourceObjectType.AttrTypes, map[string]attr.Value{
		"kind": FromString(s.Kind),
		"id":   FromString(s.ID),
	})
}

// toAllowedTrafficSources returns the sources of the set, never nil: an empty list clears them.
func toAllowedTrafficSources(ctx context.Context, set types.Set) ([]environment.AllowedTrafficSource, diag.Diagnostics) {
	var models []allowedTrafficSourceModel
	diags := set.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return nil, diags
	}

	sources := make([]environment.AllowedTrafficSource, 0, len(models))
	for _, m := range models {
		sources = append(sources, environment.AllowedTrafficSource{Kind: ToString(m.Kind), ID: ToString(m.ID)})
	}
	return sources, diags
}
