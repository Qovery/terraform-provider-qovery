package services

import (
	"context"

	"github.com/pkg/errors"

	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// Ensure environmentIsolationOpenPortsService defined types fully satisfy the environment.IsolationOpenPortsService interface.
var _ environment.IsolationOpenPortsService = environmentIsolationOpenPortsService{}

// environmentIsolationOpenPortsService implements the interface environment.IsolationOpenPortsService.
type environmentIsolationOpenPortsService struct {
	environmentRepository environment.Repository
}

// NewEnvironmentIsolationOpenPortsService return a new instance of an environment.IsolationOpenPortsService that uses the given environment.Repository.
func NewEnvironmentIsolationOpenPortsService(environmentRepository environment.Repository) (environment.IsolationOpenPortsService, error) {
	if environmentRepository == nil {
		return nil, ErrInvalidRepository
	}

	return &environmentIsolationOpenPortsService{
		environmentRepository: environmentRepository,
	}, nil
}

// Get handles the domain logic to retrieve the environment that holds the open ports.
func (s environmentIsolationOpenPortsService) Get(ctx context.Context, environmentID string) (*environment.Environment, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToGetIsolationOpenPorts.Error())
	}

	env, err := s.environmentRepository.Get(ctx, environmentID)
	if err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToGetIsolationOpenPorts.Error())
	}

	return env, nil
}

// Set handles the domain logic to replace the open ports of the environment.
func (s environmentIsolationOpenPortsService) Set(ctx context.Context, environmentID string, ports []environment.IsolationOpenPort) (*environment.Environment, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToSetIsolationOpenPorts.Error())
	}

	if ports == nil {
		ports = []environment.IsolationOpenPort{}
	}

	env, err := s.write(ctx, environmentID, ports)
	if err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToSetIsolationOpenPorts.Error())
	}

	// Qovery accepts the id of a service deleted since the list was stored, then leaves it out.
	if dropped := environment.MissingIsolationOpenPorts(ports, env.IsolationOpenPorts); len(dropped) > 0 {
		return env, errors.Wrap(environment.DroppedIsolationOpenPortsError{Ports: dropped}, environment.ErrFailedToSetIsolationOpenPorts.Error())
	}

	return env, nil
}

// Clear handles the domain logic to empty the open ports of the environment.
func (s environmentIsolationOpenPortsService) Clear(ctx context.Context, environmentID string) error {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return errors.Wrap(err, environment.ErrFailedToClearIsolationOpenPorts.Error())
	}

	_, err := s.write(ctx, environmentID, []environment.IsolationOpenPort{})
	if err != nil && !apierrors.IsErrNotFound(err) {
		return errors.Wrap(err, environment.ErrFailedToClearIsolationOpenPorts.Error())
	}

	return nil
}

// write sends the ports with the environment's current name and mode: without the mode, Qovery
// checks the edit against the default environment type, which can refuse it.
func (s environmentIsolationOpenPortsService) write(ctx context.Context, environmentID string, ports []environment.IsolationOpenPort) (*environment.Environment, error) {
	env, err := s.environmentRepository.Get(ctx, environmentID)
	if err != nil {
		return nil, err
	}

	name := env.Name
	mode := env.Mode
	return s.environmentRepository.Update(ctx, environmentID, environment.UpdateRepositoryRequest{
		Name:               &name,
		Mode:               &mode,
		IsolationOpenPorts: ports,
	})
}
