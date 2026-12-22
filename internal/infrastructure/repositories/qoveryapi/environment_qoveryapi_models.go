package qoveryapi

import (
	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
)

// newDomainCredentialsFromQovery takes a qovery.EnvironmentVariable returned by the API client and turns it into the domain model variable.Variable.
func newDomainEnvironmentFromQovery(e *qovery.Environment) (*environment.Environment, error) {
	if e == nil {
		return nil, variable.ErrNilVariable
	}

	env, err := environment.NewEnvironment(environment.NewEnvironmentParams{
		EnvironmentID: e.Id,
		ProjectID:     e.Project.Id,
		ClusterID:     e.ClusterId,
		Name:          e.Name,
		Mode:          string(e.Mode),
	})
	if err != nil {
		return nil, err
	}

	env.Isolated = e.Isolated
	env.IsolationOpenPorts = newDomainIsolationOpenPortsFromQovery(e.IsolationOpenPorts)

	return env, nil
}

func newDomainIsolationOpenPortsFromQovery(ports []qovery.EnvironmentNetworkIsolationOpenPort) []environment.IsolationOpenPort {
	openPorts := make([]environment.IsolationOpenPort, 0, len(ports))
	for _, p := range ports {
		openPorts = append(openPorts, environment.IsolationOpenPort{
			ServiceID: p.ServiceId,
			Port:      p.Port,
			Protocol:  string(p.Protocol),
		})
	}
	return openPorts
}

func newDomainNetworkIsolationStatusFromQovery(s *qovery.EnvironmentNetworkIsolationStatusResponse) *environment.NetworkIsolationStatus {
	var reason *string
	if r := s.Reason.Get(); r != nil {
		value := string(*r)
		reason = &value
	}

	return &environment.NetworkIsolationStatus{
		Isolated: s.Isolated,
		State:    string(s.State),
		Reason:   reason,
	}
}

// newQoveryEnvironmentVariableRequestFromDomain takes the domain request variable.UpsertRequest and turns it into a qovery.EnvironmentVariableRequest to make the api call.
func newQoveryCreateEnvironmentRequestFromDomain(request environment.CreateRepositoryRequest) (*qovery.CreateEnvironmentRequest, error) {
	mode, err := newQoveryCreateEnvironmentModeEnumFromDomain(request.Mode)
	if err != nil {
		return nil, err
	}

	return &qovery.CreateEnvironmentRequest{
		Name:     request.Name,
		Cluster:  request.ClusterID,
		Mode:     mode,
		Isolated: request.Isolated,
	}, nil
}

// newQoveryEnvironmentEditRequestFromDomain takes the domain request environment.C and turns it into a qovery.EnvironmentVariableRequest to make the api call.
func newQoveryEnvironmentEditRequestFromDomain(request environment.UpdateRepositoryRequest) (*qovery.EnvironmentEditRequest, error) {
	mode, err := newQoveryCreateEnvironmentModeEnumFromDomain(request.Mode)
	if err != nil {
		return nil, err
	}

	openPorts, err := newQoveryIsolationOpenPortsFromDomain(request.IsolationOpenPorts)
	if err != nil {
		return nil, err
	}

	return &qovery.EnvironmentEditRequest{
		Name:               request.Name,
		Mode:               mode,
		Isolated:           request.Isolated,
		IsolationOpenPorts: openPorts,
	}, nil
}

// newQoveryIsolationOpenPortsFromDomain keeps nil apart from empty: the client leaves a nil list
// out of the body, which Qovery reads as keep, and sends an empty one as [], which clears it.
func newQoveryIsolationOpenPortsFromDomain(ports []environment.IsolationOpenPort) ([]qovery.EnvironmentNetworkIsolationOpenPort, error) {
	if ports == nil {
		return nil, nil
	}

	openPorts := make([]qovery.EnvironmentNetworkIsolationOpenPort, 0, len(ports))
	for _, p := range ports {
		protocol, err := qovery.NewEnvironmentNetworkIsolationPortProtocolEnumFromValue(p.Protocol)
		if err != nil {
			return nil, err
		}
		openPorts = append(openPorts, *qovery.NewEnvironmentNetworkIsolationOpenPort(p.ServiceID, p.Port, *protocol))
	}
	return openPorts, nil
}

func newQoveryCreateEnvironmentModeEnumFromDomain(mode *environment.Mode) (*qovery.CreateEnvironmentModeEnum, error) {
	if mode == nil {
		return nil, nil
	}

	m, err := qovery.NewCreateEnvironmentModeEnumFromValue(mode.String())
	if err != nil {
		return nil, errors.Wrap(err, environment.ErrInvalidModeParam.Error())
	}

	return m, nil
}

// newQoveryEnvironmentDeploymentRuleEditRequest builds the full-replace edit request that changes only
// on_demand_preview, copying every other field of rule as is. It returns nil when rule already holds the value.
func newQoveryEnvironmentDeploymentRuleEditRequest(rule *qovery.EnvironmentDeploymentRule, onDemandPreview bool) *qovery.EnvironmentDeploymentRuleEditRequest {
	if rule.GetOnDemandPreview() == onDemandPreview {
		return nil
	}

	// Not NewEnvironmentDeploymentRuleEditRequest: its defaults turn auto_stop and auto_preview off.
	return &qovery.EnvironmentDeploymentRuleEditRequest{
		OnDemandPreview: &onDemandPreview,
		AutoPreview:     rule.AutoPreview,
		AutoStop:        rule.AutoStop,
		Timezone:        rule.Timezone,
		StartTime:       rule.StartTime,
		StopTime:        rule.StopTime,
		Weekdays:        rule.Weekdays,
	}
}
