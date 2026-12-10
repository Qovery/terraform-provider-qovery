//go:build unit && !integration

package job_test

import (
	"testing"

	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/autoscaling"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
	execution_command_test_helper "github.com/qovery/terraform-provider-qovery/internal/domain/execution_command/test_helper"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
	job_test_helper "github.com/qovery/terraform-provider-qovery/internal/domain/job/test_helper"
)

func validKedaScaler() autoscaling.Scaler {
	return autoscaling.Scaler{
		ScalerType: "rabbitmq",
		Enabled:    true,
		Role:       autoscaling.RolePrimary,
		Config:     autoscaling.Config{ConfigYAML: "metadata:\n  queueName: orders\n"},
	}
}

func validJobScheduleKeda() job.JobScheduleKeda {
	return job.JobScheduleKeda{
		Command:         execution_command.ExecutionCommand{Arguments: []string{"consume"}},
		MaxReplicaCount: 5,
		Scalers:         []autoscaling.Scaler{validKedaScaler()},
	}
}

func TestJobScheduleKedaValidate(t *testing.T) {
	t.Parallel()

	disabled := validKedaScaler()
	disabled.Enabled = false
	noConfig := validKedaScaler()
	noConfig.Config = autoscaling.Config{}

	testCases := []struct {
		description   string
		mutate        func(k *job.JobScheduleKeda)
		expectedError error
	}{
		{description: "valid with only the required fields", mutate: func(k *job.JobScheduleKeda) {}},
		{description: "valid with every field set", mutate: func(k *job.JobScheduleKeda) {
			k.PollingIntervalSeconds = new(int32(60))
			k.MinReplicaCount = new(int32(5))
			k.SuccessfulJobsHistoryLimit = new(int32(0))
			k.FailedJobsHistoryLimit = new(int32(3))
			k.ScalingStrategy = new(qovery.KEDAJOBSCALINGSTRATEGY_ACCURATE)
			k.MultipleScalersCalculation = new(qovery.KEDAMULTIPLESCALERSCALCULATION_SUM)
		}},
		{description: "polling interval below 1", mutate: func(k *job.JobScheduleKeda) { k.PollingIntervalSeconds = new(int32(0)) }, expectedError: job.ErrInvalidJobScheduleKedaPollingInterval},
		{description: "polling interval above 3600", mutate: func(k *job.JobScheduleKeda) { k.PollingIntervalSeconds = new(int32(3601)) }, expectedError: job.ErrInvalidJobScheduleKedaPollingInterval},
		{description: "max replica count of 0", mutate: func(k *job.JobScheduleKeda) { k.MaxReplicaCount = 0 }, expectedError: job.ErrInvalidJobScheduleKedaMaxReplicaCount},
		{description: "min replica count above max", mutate: func(k *job.JobScheduleKeda) { k.MinReplicaCount = new(int32(6)) }, expectedError: job.ErrInvalidJobScheduleKedaMinReplicaCount},
		{description: "negative min replica count", mutate: func(k *job.JobScheduleKeda) { k.MinReplicaCount = new(int32(-1)) }, expectedError: job.ErrInvalidJobScheduleKedaMinReplicaCount},
		{description: "negative successful jobs history limit", mutate: func(k *job.JobScheduleKeda) { k.SuccessfulJobsHistoryLimit = new(int32(-1)) }, expectedError: job.ErrInvalidJobScheduleKedaHistoryLimit},
		{description: "negative failed jobs history limit", mutate: func(k *job.JobScheduleKeda) { k.FailedJobsHistoryLimit = new(int32(-1)) }, expectedError: job.ErrInvalidJobScheduleKedaHistoryLimit},
		{description: "unknown scaling strategy", mutate: func(k *job.JobScheduleKeda) { k.ScalingStrategy = new(qovery.KedaJobScalingStrategy("FAST")) }, expectedError: job.ErrInvalidJobScheduleKedaScalingStrategy},
		{description: "unknown scalers calculation", mutate: func(k *job.JobScheduleKeda) {
			k.MultipleScalersCalculation = new(qovery.KedaMultipleScalersCalculation("MEDIAN"))
		}, expectedError: job.ErrInvalidJobScheduleKedaScalersCalculation},
		{description: "no scaler", mutate: func(k *job.JobScheduleKeda) { k.Scalers = nil }, expectedError: job.ErrInvalidJobScheduleKedaNoScalers},
		{description: "no enabled scaler", mutate: func(k *job.JobScheduleKeda) { k.Scalers = []autoscaling.Scaler{disabled} }, expectedError: job.ErrInvalidJobScheduleKedaNoEnabledScaler},
		{description: "one enabled scaler among disabled ones", mutate: func(k *job.JobScheduleKeda) { k.Scalers = []autoscaling.Scaler{disabled, validKedaScaler()} }},
	}

	for _, tc := range testCases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			k := validJobScheduleKeda()
			tc.mutate(&k)

			assert.Equal(t, tc.expectedError, k.Validate())
		})
	}

	t.Run("invalid scaler", func(t *testing.T) {
		t.Parallel()

		k := validJobScheduleKeda()
		k.Scalers = []autoscaling.Scaler{noConfig}

		err := k.Validate()
		require.Error(t, err)
		assert.ErrorContains(t, err, job.ErrInvalidJobScheduleKedaScaler.Error())
		assert.ErrorContains(t, err, autoscaling.ErrInvalidConfig.Error())
	})
}

func TestNewJobScheduleKeda(t *testing.T) {
	t.Parallel()

	k, err := job.NewJobScheduleKeda(job.NewJobScheduleKedaParams{
		Command:                execution_command_test_helper.DefaultValidNewExecutionCommandParams,
		PollingIntervalSeconds: new(int32(15)),
		MaxReplicaCount:        3,
		Scalers:                []autoscaling.Scaler{validKedaScaler()},
	})
	require.NoError(t, err)
	assert.Equal(t, execution_command_test_helper.DefaultValidNewExecutionCommandParams.Arguments, k.Command.Arguments)
	assert.Equal(t, execution_command_test_helper.DefaultValidNewExecutionCommandParams.Entrypoint, k.Command.Entrypoint)
	assert.Equal(t, int32(15), *k.PollingIntervalSeconds)
	assert.Equal(t, int32(3), k.MaxReplicaCount)

	_, err = job.NewJobScheduleKeda(job.NewJobScheduleKedaParams{MaxReplicaCount: 3})
	assert.Equal(t, job.ErrInvalidJobScheduleKedaNoScalers, err)
}

func TestJobScheduleWithKeda(t *testing.T) {
	t.Parallel()

	keda := validJobScheduleKeda()
	lifecycleType := qovery.JOBLIFECYCLETYPEENUM_GENERIC

	testCases := []struct {
		description   string
		schedule      job.JobSchedule
		expectedError error
	}{
		{description: "keda alone", schedule: job.JobSchedule{Keda: &keda}},
		{description: "keda and cron", schedule: job.JobSchedule{Keda: &keda, CronJob: &job_test_helper.DefaultValidJobScheduledCronCron}, expectedError: job.ErrInvalidJobScheduleWrongScheduleParams},
		{description: "keda and on start", schedule: job.JobSchedule{Keda: &keda, OnStart: &execution_command_test_helper.DefaultValidExecutionCommand}, expectedError: job.ErrInvalidJobScheduleWrongScheduleParams},
		{description: "keda and lifecycle type", schedule: job.JobSchedule{Keda: &keda, LifecycleType: &lifecycleType}, expectedError: job.ErrInvalidJobLifecycleType},
	}

	for _, tc := range testCases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.expectedError, tc.schedule.Validate())
		})
	}

	t.Run("invalid keda", func(t *testing.T) {
		t.Parallel()

		invalid := validJobScheduleKeda()
		invalid.MaxReplicaCount = 0

		err := job.JobSchedule{Keda: &invalid}.Validate()
		require.Error(t, err)
		assert.ErrorContains(t, err, job.ErrInvalidJobScheduleKedaParam.Error())
	})

	t.Run("NewJobSchedule builds a keda schedule", func(t *testing.T) {
		t.Parallel()

		s, err := job.NewJobSchedule(job.NewJobScheduleParams{
			Keda: &job.NewJobScheduleKedaParams{
				MaxReplicaCount: 2,
				Scalers:         []autoscaling.Scaler{validKedaScaler()},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, s.Keda)
		assert.Nil(t, s.CronJob)
		assert.Equal(t, int32(2), s.Keda.MaxReplicaCount)
	})
}
