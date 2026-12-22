package qovery

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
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
