package services

import (
	"context"
	"fmt"

	"github.com/pkg/errors"

	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// Ensure environmentAllowedTrafficSourcesService defined types fully satisfy the environment.AllowedTrafficSourcesService interface.
var _ environment.AllowedTrafficSourcesService = environmentAllowedTrafficSourcesService{}

// environmentAllowedTrafficSourcesService implements the interface environment.AllowedTrafficSourcesService.
type environmentAllowedTrafficSourcesService struct {
	allowedTrafficSourcesRepository environment.AllowedTrafficSourcesRepository
	environmentRepository           environment.Repository
}

// NewEnvironmentAllowedTrafficSourcesService return a new instance of an environment.AllowedTrafficSourcesService.
// The environment.Repository confirms that an environment is gone.
func NewEnvironmentAllowedTrafficSourcesService(allowedTrafficSourcesRepository environment.AllowedTrafficSourcesRepository, environmentRepository environment.Repository) (environment.AllowedTrafficSourcesService, error) {
	if allowedTrafficSourcesRepository == nil || environmentRepository == nil {
		return nil, ErrInvalidRepository
	}

	return &environmentAllowedTrafficSourcesService{
		allowedTrafficSourcesRepository: allowedTrafficSourcesRepository,
		environmentRepository:           environmentRepository,
	}, nil
}

// writeKind picks what an unknown outcome leaves in the state.
type writeKind int

const (
	writeCreate writeKind = iota
	writeUpdate
)

// Get handles the domain logic to read the allowed traffic sources of the environment.
func (s environmentAllowedTrafficSourcesService) Get(ctx context.Context, environmentID string) (*environment.AllowedTrafficSources, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToGetAllowedTrafficSources.Error())
	}

	list, err := s.get(ctx, environmentID)
	if err != nil {
		return nil, errors.Wrap(err, environment.ErrFailedToGetAllowedTrafficSources.Error())
	}
	return list, nil
}

// Create handles the domain logic to write the list of an environment that holds no other list.
func (s environmentAllowedTrafficSourcesService) Create(ctx context.Context, environmentID string, sources []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return environment.AllowedTrafficSourcesWrite{}, errors.Wrap(err, environment.ErrFailedToCreateAllowedTrafficSources.Error())
	}

	// Writing over a different list would drop its entries unseen, hidden ones included, which
	// this token may not be able to add back.
	current, err := s.get(ctx, environmentID)
	if err != nil {
		return environment.AllowedTrafficSourcesWrite{}, errors.Wrap(err, environment.ErrFailedToCreateAllowedTrafficSources.Error())
	}
	if len(current.Sources) > 0 && !environment.SameAllowedTrafficSources(current.Sources, sources) {
		return environment.AllowedTrafficSourcesWrite{}, environment.AllowedTrafficSourcesExistError{
			EnvironmentID: environmentID,
			Existing:      len(current.Sources),
			Planned:       len(sources),
		}
	}

	write, err := s.write(ctx, environmentID, sources, writeCreate)
	if err != nil {
		return write, errors.Wrap(err, environment.ErrFailedToCreateAllowedTrafficSources.Error())
	}
	return write, nil
}

// Set handles the domain logic to replace the allowed traffic sources of the environment.
func (s environmentAllowedTrafficSourcesService) Set(ctx context.Context, environmentID string, sources []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return environment.AllowedTrafficSourcesWrite{}, errors.Wrap(err, environment.ErrFailedToSetAllowedTrafficSources.Error())
	}

	write, err := s.write(ctx, environmentID, sources, writeUpdate)
	if err != nil {
		return write, errors.Wrap(err, environment.ErrFailedToSetAllowedTrafficSources.Error())
	}
	return write, nil
}

// Clear handles the domain logic to empty the allowed traffic sources of the environment.
func (s environmentAllowedTrafficSourcesService) Clear(ctx context.Context, environmentID string) (environment.AllowedTrafficSourcesWrite, error) {
	if err := validateUUIDParam(environmentID, environment.ErrInvalidEnvironmentIDParam); err != nil {
		return environment.AllowedTrafficSourcesWrite{}, errors.Wrap(err, environment.ErrFailedToClearAllowedTrafficSources.Error())
	}

	write, err := s.clear(ctx, environmentID)
	if err != nil {
		return write, errors.Wrap(err, environment.ErrFailedToClearAllowedTrafficSources.Error())
	}
	return write, nil
}

// get reads the list. Its error is a 404 only once the environment itself answers 404.
func (s environmentAllowedTrafficSourcesService) get(ctx context.Context, environmentID string) (*environment.AllowedTrafficSources, error) {
	list, err := s.allowedTrafficSourcesRepository.Get(ctx, environmentID)
	if apierrors.IsErrHTTPNotFound(err) {
		return nil, s.confirmGone(ctx, environmentID, err)
	}
	return list, err
}

// confirmGone returns the environment's own 404 when it is gone. Otherwise it returns an error
// that is no 404, so the resource stays in the state.
func (s environmentAllowedTrafficSourcesService) confirmGone(ctx context.Context, environmentID string, routeErr error) error {
	_, err := s.environmentRepository.Get(ctx, environmentID)
	if apierrors.IsErrHTTPNotFound(err) {
		return err
	}
	if err != nil {
		return fmt.Errorf("the allowed traffic sources of environment %s answered 404 (%s), and reading the environment failed: %s", environmentID, routeErr.Error(), err.Error())
	}
	return fmt.Errorf("the allowed traffic sources of environment %s answered 404 while the environment still exists: %s", environmentID, routeErr.Error())
}

func (s environmentAllowedTrafficSourcesService) write(ctx context.Context, environmentID string, sources []environment.AllowedTrafficSource, kind writeKind) (environment.AllowedTrafficSourcesWrite, error) {
	if sources == nil {
		sources = []environment.AllowedTrafficSource{}
	}

	saved, err := s.allowedTrafficSourcesRepository.Set(ctx, environmentID, sources)
	if err == nil {
		write := environment.AllowedTrafficSourcesWrite{
			Recorded: saved,
			Warnings: environment.AllowedTrafficSourcesWarnings(environmentID, saved, true),
		}
		return write, mismatch(sources, saved)
	}

	var unknown environment.AllowedTrafficSourcesUnknownOutcomeError
	if !errors.As(err, &unknown) {
		// Refused: Qovery saved nothing, so the state stays as it was.
		return environment.AllowedTrafficSourcesWrite{}, err
	}

	held, readErr := s.get(ctx, environmentID)
	if readErr != nil {
		write := environment.AllowedTrafficSourcesWrite{}
		if kind == writeCreate {
			// Track the planned list, so a refresh reads what Qovery holds and a destroy clears it.
			write.Recorded = &environment.AllowedTrafficSources{Sources: sources}
		}
		return write, fmt.Errorf("the outcome of the write is unknown (%s), and reading the list back failed: %w", err.Error(), readErr)
	}

	write := environment.AllowedTrafficSourcesWrite{
		Recorded: held,
		Warnings: environment.AllowedTrafficSourcesWarnings(environmentID, held, true),
	}
	if mismatchErr := mismatch(sources, held); mismatchErr != nil {
		return write, fmt.Errorf("the outcome of the write is unknown (%s): %w", err.Error(), mismatchErr)
	}
	write.Warnings = append([]string{lostAnswerWarning(environmentID, err)}, write.Warnings...)
	return write, nil
}

func (s environmentAllowedTrafficSourcesService) clear(ctx context.Context, environmentID string) (environment.AllowedTrafficSourcesWrite, error) {
	saved, err := s.allowedTrafficSourcesRepository.Set(ctx, environmentID, []environment.AllowedTrafficSource{})
	if err == nil {
		write := environment.AllowedTrafficSourcesWrite{
			Recorded: saved,
			Warnings: environment.AllowedTrafficSourcesWarnings(environmentID, saved, false),
		}
		return write, mismatch(nil, saved)
	}

	if apierrors.IsErrHTTPNotFound(err) {
		if gone := s.confirmGone(ctx, environmentID, err); !apierrors.IsErrHTTPNotFound(gone) {
			return environment.AllowedTrafficSourcesWrite{}, gone
		}
		return environment.AllowedTrafficSourcesWrite{}, nil
	}

	var unknown environment.AllowedTrafficSourcesUnknownOutcomeError
	if !errors.As(err, &unknown) {
		return environment.AllowedTrafficSourcesWrite{}, err
	}

	// The resource leaves the state only once Qovery shows an empty list.
	held, readErr := s.get(ctx, environmentID)
	if apierrors.IsErrHTTPNotFound(readErr) {
		return environment.AllowedTrafficSourcesWrite{}, nil
	}
	if readErr != nil {
		return environment.AllowedTrafficSourcesWrite{}, fmt.Errorf("the outcome of the write is unknown (%s), and reading the list back failed: %w", err.Error(), readErr)
	}
	if mismatchErr := mismatch(nil, held); mismatchErr != nil {
		return environment.AllowedTrafficSourcesWrite{Recorded: held}, fmt.Errorf("the outcome of the write is unknown (%s): %w", err.Error(), mismatchErr)
	}
	return environment.AllowedTrafficSourcesWrite{
		Recorded: held,
		Warnings: append([]string{lostAnswerWarning(environmentID, err)}, environment.AllowedTrafficSourcesWarnings(environmentID, held, false)...),
	}, nil
}

// mismatch returns an error when Qovery's list differs from the one written.
func mismatch(written []environment.AllowedTrafficSource, held *environment.AllowedTrafficSources) error {
	missing, extra := environment.DiffAllowedTrafficSources(written, held.Sources)
	if len(missing) == 0 && len(extra) == 0 {
		return nil
	}
	return environment.AllowedTrafficSourcesMismatchError{Missing: missing, Extra: extra}
}

func lostAnswerWarning(environmentID string, err error) string {
	return fmt.Sprintf("Qovery's answer to the write of environment %s's allowed traffic sources was lost (%s). Reading the list back shows the one in the configuration, so the write went through.", environmentID, err.Error())
}
