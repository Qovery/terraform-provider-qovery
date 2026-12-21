package environment

import (
	"context"
	"fmt"
	"strings"

	"github.com/pkg/errors"
)

var (
	ErrFailedToGetIsolationOpenPorts   = errors.New("failed to get the open ports of the environment")
	ErrFailedToSetIsolationOpenPorts   = errors.New("failed to set the open ports of the environment")
	ErrFailedToClearIsolationOpenPorts = errors.New("failed to clear the open ports of the environment")
	// Returned for a preview environment, which Qovery's API never edits.
	ErrPreviewEnvironmentOpenPortsImport = errors.New("the open ports of a preview environment can't be imported, as Qovery's API doesn't edit preview environments")
	ErrPreviewEnvironmentOpenPorts       = errors.New("the open ports of a preview environment can't be managed, as Qovery's API doesn't edit preview environments: drop the resource with `terraform state rm`, which leaves the environment's ports as they are")
)

// IsolationOpenPortsService handles the open ports of an environment as one list, apart from the
// environment's other settings.
type IsolationOpenPortsService interface {
	Get(ctx context.Context, environmentID string) (*Environment, error)
	// Set replaces the list. It returns the environment Qovery answers with, also along with a
	// DroppedIsolationOpenPortsError.
	Set(ctx context.Context, environmentID string, ports []IsolationOpenPort) (*Environment, error)
	// Clear empties the list. An environment that no longer exists counts as cleared.
	Clear(ctx context.Context, environmentID string) error
}

// DroppedIsolationOpenPortsError tells that Qovery left out requested ports from the list it kept.
type DroppedIsolationOpenPortsError struct {
	Ports []IsolationOpenPort
}

func (e DroppedIsolationOpenPortsError) Error() string {
	entries := make([]string, 0, len(e.Ports))
	for _, p := range e.Ports {
		entries = append(entries, fmt.Sprintf("service_id %s, port %d, protocol %s", p.ServiceID, p.Port, p.Protocol))
	}
	return fmt.Sprintf(
		"Qovery did not keep these open ports, as their service is no longer in the environment: [%s]. Remove these entries from `ports`.",
		strings.Join(entries, "; "),
	)
}

// MissingIsolationOpenPorts returns the ports of requested that applied doesn't hold.
func MissingIsolationOpenPorts(requested []IsolationOpenPort, applied []IsolationOpenPort) []IsolationOpenPort {
	held := make(map[IsolationOpenPort]struct{}, len(applied))
	for _, p := range applied {
		held[p] = struct{}{}
	}

	var missing []IsolationOpenPort
	for _, p := range requested {
		if _, ok := held[p]; !ok {
			missing = append(missing, p)
		}
	}
	return missing
}
