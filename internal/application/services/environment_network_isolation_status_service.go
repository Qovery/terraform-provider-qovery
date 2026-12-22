package services

import (
	"context"

	"github.com/pkg/errors"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// Ensure environmentNetworkIsolationStatusService defined types fully satisfy the environment.NetworkIsolationStatusService interface.
var _ environment.NetworkIsolationStatusService = environmentNetworkIsolationStatusService{}

// environmentNetworkIsolationStatusService implements the interface environment.NetworkIsolationStatusService.
type environmentNetworkIsolationStatusService struct {
	environmentRepository environment.Repository
}

// NewEnvironmentNetworkIsolationStatusService return a new instance of an environment.NetworkIsolationStatusService that uses the given environment.Repository.
func NewEnvironmentNetworkIsolationStatusService(environmentRepository environment.Repository) (environment.NetworkIsolationStatusService, error) {
	if environmentRepository == nil {
		return nil, ErrInvalidRepository
	}

	return &environmentNetworkIsolationStatusService{
		environmentRepository: environmentRepository,
	}, nil
}

// Get handles the domain logic to retrieve the network isolation status of an environment.
func (s environmentNetworkIsolationStatusService) Get(ctx context.Context, environmentID string) (*environment.NetworkIsolationStatus, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToGetNetworkIsolationStatus.Error())
	}

	status, err := s.environmentRepository.GetNetworkIsolationStatus(ctx, environmentID)
	if err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToGetNetworkIsolationStatus.Error())
	}

	return status, nil
}
