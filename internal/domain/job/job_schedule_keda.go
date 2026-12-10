package job

import (
	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/autoscaling"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
)

var (
	ErrInvalidJobScheduleKedaCommandParam       = errors.New("invalid `command` param")
	ErrInvalidJobScheduleKedaPollingInterval    = errors.New("invalid `polling_interval_seconds` param: must be between 1 and 3600")
	ErrInvalidJobScheduleKedaMaxReplicaCount    = errors.New("invalid `max_replica_count` param: must be at least 1")
	ErrInvalidJobScheduleKedaMinReplicaCount    = errors.New("invalid `min_replica_count` param: must be between 0 and `max_replica_count`")
	ErrInvalidJobScheduleKedaHistoryLimit       = errors.New("invalid jobs history limit: must be at least 0")
	ErrInvalidJobScheduleKedaScalingStrategy    = errors.New("invalid `scaling_strategy` param")
	ErrInvalidJobScheduleKedaScalersCalculation = errors.New("invalid `multiple_scalers_calculation` param")
	ErrInvalidJobScheduleKedaNoScalers          = errors.New("invalid `scalers` param: at least one scaler is required")
	ErrInvalidJobScheduleKedaNoEnabledScaler    = errors.New("invalid `scalers` param: at least one scaler must be enabled")
	ErrInvalidJobScheduleKedaScaler             = errors.New("invalid `scalers` param")
)

// Bounds and defaults of a KEDA schedule, as the API sets them.
const (
	MinJobScheduleKedaPollingIntervalSeconds     = 1
	MaxJobScheduleKedaPollingIntervalSeconds     = 3600
	DefaultJobScheduleKedaPollingIntervalSeconds = 30
	MinJobScheduleKedaMaxReplicaCount            = 1
)

// JobScheduleKeda is the schedule of a job run by KEDA through a ScaledJob: KEDA polls the
// scalers and starts one job per pending event, up to MaxReplicaCount at the same time.
// The nil pointers leave KEDA's default.
type JobScheduleKeda struct {
	Command                    execution_command.ExecutionCommand
	PollingIntervalSeconds     *int32
	MaxReplicaCount            int32
	MinReplicaCount            *int32
	SuccessfulJobsHistoryLimit *int32
	FailedJobsHistoryLimit     *int32
	ScalingStrategy            *qovery.KedaJobScalingStrategy
	MultipleScalersCalculation *qovery.KedaMultipleScalersCalculation
	Scalers                    []autoscaling.Scaler
}

// Validate returns an error to tell whether the JobScheduleKeda is valid or not, with the
// constraints the API enforces.
func (k JobScheduleKeda) Validate() error {
	if err := k.Command.Validate(); err != nil {
		return errors.Wrap(err, ErrInvalidJobScheduleKedaCommandParam.Error())
	}

	if p := k.PollingIntervalSeconds; p != nil && (*p < MinJobScheduleKedaPollingIntervalSeconds || *p > MaxJobScheduleKedaPollingIntervalSeconds) {
		return ErrInvalidJobScheduleKedaPollingInterval
	}

	if k.MaxReplicaCount < MinJobScheduleKedaMaxReplicaCount {
		return ErrInvalidJobScheduleKedaMaxReplicaCount
	}

	if m := k.MinReplicaCount; m != nil && (*m < 0 || *m > k.MaxReplicaCount) {
		return ErrInvalidJobScheduleKedaMinReplicaCount
	}

	for _, limit := range []*int32{k.SuccessfulJobsHistoryLimit, k.FailedJobsHistoryLimit} {
		if limit != nil && *limit < 0 {
			return ErrInvalidJobScheduleKedaHistoryLimit
		}
	}

	if k.ScalingStrategy != nil && !k.ScalingStrategy.IsValid() {
		return ErrInvalidJobScheduleKedaScalingStrategy
	}

	if k.MultipleScalersCalculation != nil && !k.MultipleScalersCalculation.IsValid() {
		return ErrInvalidJobScheduleKedaScalersCalculation
	}

	if len(k.Scalers) == 0 {
		return ErrInvalidJobScheduleKedaNoScalers
	}

	hasEnabledScaler := false
	for _, s := range k.Scalers {
		if err := s.Validate(); err != nil {
			return errors.Wrap(err, ErrInvalidJobScheduleKedaScaler.Error())
		}
		hasEnabledScaler = hasEnabledScaler || s.Enabled
	}
	if !hasEnabledScaler {
		return ErrInvalidJobScheduleKedaNoEnabledScaler
	}

	return nil
}

// NewJobScheduleKedaParams holds the params of NewJobScheduleKeda.
type NewJobScheduleKedaParams struct {
	Command                    execution_command.NewExecutionCommandParams
	PollingIntervalSeconds     *int32
	MaxReplicaCount            int32
	MinReplicaCount            *int32
	SuccessfulJobsHistoryLimit *int32
	FailedJobsHistoryLimit     *int32
	ScalingStrategy            *qovery.KedaJobScalingStrategy
	MultipleScalersCalculation *qovery.KedaMultipleScalersCalculation
	Scalers                    []autoscaling.Scaler
}

// NewJobScheduleKeda returns a new instance of a JobScheduleKeda, validated.
func NewJobScheduleKeda(params NewJobScheduleKedaParams) (*JobScheduleKeda, error) {
	command, err := execution_command.NewExecutionCommand(params.Command)
	if err != nil {
		return nil, errors.Wrap(err, ErrInvalidJobScheduleKedaCommandParam.Error())
	}

	newJobScheduleKeda := &JobScheduleKeda{
		Command:                    *command,
		PollingIntervalSeconds:     params.PollingIntervalSeconds,
		MaxReplicaCount:            params.MaxReplicaCount,
		MinReplicaCount:            params.MinReplicaCount,
		SuccessfulJobsHistoryLimit: params.SuccessfulJobsHistoryLimit,
		FailedJobsHistoryLimit:     params.FailedJobsHistoryLimit,
		ScalingStrategy:            params.ScalingStrategy,
		MultipleScalersCalculation: params.MultipleScalersCalculation,
		Scalers:                    params.Scalers,
	}

	if err := newJobScheduleKeda.Validate(); err != nil {
		return nil, err
	}

	return newJobScheduleKeda, nil
}
