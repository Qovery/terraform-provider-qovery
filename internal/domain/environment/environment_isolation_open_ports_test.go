//go:build unit && !integration
// +build unit,!integration

package environment_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

func TestMissingIsolationOpenPorts(t *testing.T) {
	t.Parallel()

	web := environment.IsolationOpenPort{ServiceID: "a", Port: 8080, Protocol: "TCP"}
	dns := environment.IsolationOpenPort{ServiceID: "a", Port: 53, Protocol: "UDP"}

	testCases := []struct {
		TestName  string
		Requested []environment.IsolationOpenPort
		Applied   []environment.IsolationOpenPort
		Expected  []environment.IsolationOpenPort
	}{
		{TestName: "all_kept", Requested: []environment.IsolationOpenPort{web, dns}, Applied: []environment.IsolationOpenPort{dns, web}},
		{TestName: "none_requested", Requested: []environment.IsolationOpenPort{}, Applied: []environment.IsolationOpenPort{}},
		{TestName: "one_dropped", Requested: []environment.IsolationOpenPort{web, dns}, Applied: []environment.IsolationOpenPort{web}, Expected: []environment.IsolationOpenPort{dns}},
		{TestName: "same_port_other_protocol_is_another_entry", Requested: []environment.IsolationOpenPort{web}, Applied: []environment.IsolationOpenPort{{ServiceID: "a", Port: 8080, Protocol: "UDP"}}, Expected: []environment.IsolationOpenPort{web}},
		{TestName: "all_dropped", Requested: []environment.IsolationOpenPort{web}, Applied: []environment.IsolationOpenPort{}, Expected: []environment.IsolationOpenPort{web}},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.Expected, environment.MissingIsolationOpenPorts(tc.Requested, tc.Applied))
		})
	}
}

func TestDroppedIsolationOpenPortsError(t *testing.T) {
	t.Parallel()

	err := environment.DroppedIsolationOpenPortsError{Ports: []environment.IsolationOpenPort{
		{ServiceID: "11111111-1111-1111-1111-111111111111", Port: 8080, Protocol: "TCP"},
		{ServiceID: "22222222-2222-2222-2222-222222222222", Port: 53, Protocol: "UDP"},
	}}

	assert.Equal(t,
		"Qovery did not keep these open ports, as their service is no longer in the environment: "+
			"[service_id 11111111-1111-1111-1111-111111111111, port 8080, protocol TCP; service_id 22222222-2222-2222-2222-222222222222, port 53, protocol UDP]. "+
			"Remove these entries from `ports`.",
		err.Error())
}
