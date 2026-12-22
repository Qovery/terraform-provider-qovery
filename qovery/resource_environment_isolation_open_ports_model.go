package qovery

import (
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

type EnvironmentIsolationOpenPorts struct {
	Id            types.String `tfsdk:"id"`
	EnvironmentId types.String `tfsdk:"environment_id"`
	Ports         types.Set    `tfsdk:"ports"`
}

func convertDomainEnvironmentToEnvironmentIsolationOpenPorts(env *environment.Environment) EnvironmentIsolationOpenPorts {
	return EnvironmentIsolationOpenPorts{
		Id:            FromString(env.ID.String()),
		EnvironmentId: FromString(env.ID.String()),
		Ports:         fromIsolationOpenPorts(env.IsolationOpenPorts),
	}
}
