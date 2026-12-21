package services

import (
	"context"
	"net/http"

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

	env, err := s.environmentRepository.Get(ctx, environmentID)
	if apierrors.IsErrNotFound(err) {
		return nil
	}
	if err != nil {
		return errors.Wrap(err, environment.ErrFailedToClearIsolationOpenPorts.Error())
	}

	// Only a 404 counts as gone here: the environment was just read, so a 403 is a refused edit
	// that would leave the ports open.
	_, err = s.update(ctx, env, []environment.IsolationOpenPort{})
	if err != nil && !isStatusNotFound(err) {
		return errors.Wrap(err, environment.ErrFailedToClearIsolationOpenPorts.Error())
	}

	return nil
}

func (s environmentIsolationOpenPortsService) write(ctx context.Context, environmentID string, ports []environment.IsolationOpenPort) (*environment.Environment, error) {
	env, err := s.environmentRepository.Get(ctx, environmentID)
	if err != nil {
		return nil, err
	}

	return s.update(ctx, env, ports)
}

// update sends the ports with the environment's current name and mode: without the mode, Qovery
// checks the edit against the default environment type, which can refuse it.
func (s environmentIsolationOpenPortsService) update(ctx context.Context, env *environment.Environment, ports []environment.IsolationOpenPort) (*environment.Environment, error) {
	if env.Mode == environment.ModePreview {
		return nil, environment.ErrPreviewEnvironmentOpenPorts
	}

	name := env.Name
	mode := env.Mode
	return s.environmentRepository.Update(ctx, env.ID.String(), environment.UpdateRepositoryRequest{
		Name:               &name,
		Mode:               &mode,
		IsolationOpenPorts: ports,
	})
}

func isStatusNotFound(err error) bool {
	apiErr := apierrors.NewAPIErrorFromError(err)
	return apiErr != nil && apiErr.Resp != nil && apiErr.Resp.StatusCode == http.StatusNotFound
}
