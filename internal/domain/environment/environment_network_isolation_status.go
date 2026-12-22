package environment

import (
	"context"

	"github.com/pkg/errors"
)

var (
	ErrFailedToGetNetworkIsolationStatus = errors.New("failed to get the network isolation status of the environment")
	ErrEmptyNetworkIsolationStatus       = errors.New("Qovery answered with no network isolation status")
)

// NetworkIsolationStatus tells what an environment asks for in network isolation, and whether
// Qovery applies it.
type NetworkIsolationStatus struct {
	Isolated bool
	State    string
	// Reason is nil with APPLIED, except BASE_POLICY_ONLY on a catalog-managed cluster.
	Reason *string
}

// NetworkIsolationStatusService reads the network isolation status of an environment.
type NetworkIsolationStatusService interface {
	Get(ctx context.Context, environmentID string) (*NetworkIsolationStatus, error)
}
