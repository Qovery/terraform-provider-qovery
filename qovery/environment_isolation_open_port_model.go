package qovery

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

var isolationOpenPortObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"service_id": types.StringType,
		"port":       types.Int64Type,
		"protocol":   types.StringType,
	},
}

// fromIsolationOpenPorts returns the ports as a set, empty when there are none.
func fromIsolationOpenPorts(ports []environment.IsolationOpenPort) types.Set {
	elements := make([]attr.Value, 0, len(ports))
	for _, p := range ports {
		elements = append(elements, types.ObjectValueMust(isolationOpenPortObjectType.AttrTypes, map[string]attr.Value{
			"service_id": FromString(p.ServiceID),
			"port":       FromInt32(p.Port),
			"protocol":   FromString(p.Protocol),
		}))
	}
	return types.SetValueMust(isolationOpenPortObjectType, elements)
}

type isolationOpenPortModel struct {
	ServiceID types.String `tfsdk:"service_id"`
	Port      types.Int64  `tfsdk:"port"`
	Protocol  types.String `tfsdk:"protocol"`
}

// toIsolationOpenPorts returns the ports of the set, never nil: an empty list clears them.
func toIsolationOpenPorts(ctx context.Context, set types.Set) ([]environment.IsolationOpenPort, diag.Diagnostics) {
	var models []isolationOpenPortModel
	diags := set.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return nil, diags
	}

	ports := make([]environment.IsolationOpenPort, 0, len(models))
	for _, m := range models {
		ports = append(ports, environment.IsolationOpenPort{
			ServiceID: ToString(m.ServiceID),
			Port:      ToInt32(m.Port),
			Protocol:  ToString(m.Protocol),
		})
	}
	return ports, diags
}
