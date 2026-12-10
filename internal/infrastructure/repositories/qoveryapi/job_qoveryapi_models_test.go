//go:build unit && !integration
// +build unit,!integration

package qoveryapi

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/autoscaling"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
)

// TestGetAggregateJobResponse_EphemeralStorage guards that the ephemeral storage
// value is carried over from both the cron and lifecycle job responses, and that
// an unset value stays nil (so the platform default is preserved).
func TestGetAggregateJobResponse_EphemeralStorage(t *testing.T) {
	t.Parallel()

	ephemeralStorage := int32(4)

	testCases := []struct {
		TestName string
		Response *qovery.JobResponse
		Expected *int32
	}{
		{
			TestName: "cron_job_with_ephemeral_storage",
			Response: &qovery.JobResponse{
				CronJobResponse: &qovery.CronJobResponse{
					EphemeralStorageInGib: &ephemeralStorage,
				},
			},
			Expected: &ephemeralStorage,
		},
		{
			TestName: "lifecycle_job_with_ephemeral_storage",
			Response: &qovery.JobResponse{
				LifecycleJobResponse: &qovery.LifecycleJobResponse{
					EphemeralStorageInGib: &ephemeralStorage,
				},
			},
			Expected: &ephemeralStorage,
		},
		{
			TestName: "cron_job_without_ephemeral_storage",
			Response: &qovery.JobResponse{
				CronJobResponse: &qovery.CronJobResponse{},
			},
			Expected: nil,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			aggregate := getAggregateJobResponse(tc.Response)
			assert.Equal(t, tc.Expected, aggregate.EphemeralStorage)
		})
	}
}

func TestGetAggregateJobResponse_Source(t *testing.T) {
	t.Parallel()

	imageSource := `{"image": {"image_name": "busybox", "tag": "1.36", "registry": {"id": "2b1f5d0e-2c7a-4f43-9d3a-8f1c6b1a2e10", "name": "Docker Hub", "url": "https://docker.io", "kind": "DOCKER_HUB"}}}`
	dockerSource := `{"docker": {"git_repository": {"provider": "GITHUB", "owner": "acme", "url": "https://github.com/acme/jobs.git", "name": "acme/jobs"}, "dockerfile_path": "Dockerfile"}}`

	testCases := []struct {
		TestName     string
		Lifecycle    bool
		Source       string
		ExpectImage  bool
		ExpectDocker bool
	}{
		{TestName: "cron_job_image", Source: imageSource, ExpectImage: true},
		{TestName: "cron_job_docker", Source: dockerSource, ExpectDocker: true},
		{TestName: "lifecycle_job_image", Lifecycle: true, Source: imageSource, ExpectImage: true},
		{TestName: "lifecycle_job_docker", Lifecycle: true, Source: dockerSource, ExpectDocker: true},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			var source qovery.BaseJobResponseAllOfSource
			require.NoError(t, json.Unmarshal([]byte(tc.Source), &source))

			response := &qovery.JobResponse{CronJobResponse: &qovery.CronJobResponse{Source: source}}
			if tc.Lifecycle {
				response = &qovery.JobResponse{LifecycleJobResponse: &qovery.LifecycleJobResponse{Source: source}}
			}

			aggregate := getAggregateJobResponse(response)
			assert.Equal(t, tc.ExpectImage, aggregate.Source.Image != nil)
			assert.Equal(t, tc.ExpectDocker, aggregate.Source.Docker != nil)
		})
	}
}

// TestNewQoveryJobRequestFromDomain_EphemeralStorage guards the domain→request
// direction: a set value is forwarded and an unset value stays nil (omitempty →
// no payload sent, so the platform default is used).
func TestNewQoveryJobRequestFromDomain_EphemeralStorage(t *testing.T) {
	t.Parallel()

	ephemeralStorage := int32(8)

	testCases := []struct {
		TestName string
		Request  job.UpsertRepositoryRequest
		Expected *int32
	}{
		{
			TestName: "with_ephemeral_storage",
			Request:  job.UpsertRepositoryRequest{Name: "test-job", EphemeralStorage: &ephemeralStorage},
			Expected: &ephemeralStorage,
		},
		{
			TestName: "without_ephemeral_storage",
			Request:  job.UpsertRepositoryRequest{Name: "test-job"},
			Expected: nil,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			req, err := newQoveryJobRequestFromDomain(tc.Request, nil)
			assert.NoError(t, err)
			assert.Equal(t, tc.Expected, req.EphemeralStorageInGib)
		})
	}
}

// TestNewQoveryJobRequestFromDomain_CronTimezone guards that the cron timezone read from the API
// is sent back on update, and that create sends none: q-core resets an omitted timezone to
// Etc/UTC, and the provider does not manage it (QOV-2330).
func TestNewQoveryJobRequestFromDomain_CronTimezone(t *testing.T) {
	t.Parallel()

	timezone := "Europe/Paris"
	cronSchedule := job.JobSchedule{CronJob: &job.JobScheduleCron{Schedule: "*/2 * * * *"}}

	testCases := []struct {
		TestName     string
		CronTimezone *string
		Expected     *string
	}{
		{
			TestName:     "update_resends_the_current_timezone",
			CronTimezone: &timezone,
			Expected:     &timezone,
		},
		{
			TestName:     "create_sends_no_timezone",
			CronTimezone: nil,
			Expected:     nil,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			req, err := newQoveryJobRequestFromDomain(job.UpsertRepositoryRequest{Name: "test-job", Schedule: cronSchedule}, tc.CronTimezone)
			assert.NoError(t, err)
			if assert.NotNil(t, req.Schedule.Cronjob) {
				assert.Equal(t, tc.Expected, req.Schedule.Cronjob.Timezone)
			}
		})
	}
}

// TestNewDomainJobFromQovery_ImageRegistryID guards that the registry of an image source is read
// from source.image.registry.id: the client no longer has a source.image.registry_id field.
func TestNewDomainJobFromQovery_ImageRegistryID(t *testing.T) {
	t.Parallel()

	registryID := uuid.NewString()
	testCases := []struct {
		TestName string
		Image    string
	}{
		{
			TestName: "registry_id_and_registry",
			Image:    fmt.Sprintf(`{"image_name":"busybox","tag":"1.36","registry_id":%q,"registry":{"id":%q,"name":"Docker Hub","url":"https://docker.io","kind":"DOCKER_HUB"}}`, registryID, registryID),
		},
		{
			TestName: "registry_only",
			Image:    fmt.Sprintf(`{"image_name":"busybox","tag":"1.36","registry":{"id":%q,"name":"Docker Hub","url":"https://docker.io","kind":"DOCKER_HUB"}}`, registryID),
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			body := fmt.Sprintf(`{
				"id": %q, "created_at": "2026-01-01T00:00:00Z", "environment": {"id": %q},
				"maximum_cpu": 4000, "maximum_memory": 8192, "maximum_gpu": 0,
				"name": "test-job", "cpu": 500, "memory": 512, "gpu": 0, "auto_preview": false,
				"source": {"image": %s},
				"healthchecks": {}, "icon_uri": "app://qovery-console/cron-job", "service_type": "JOB", "job_type": "CRON",
				"schedule": {"cronjob": {"timezone": "Etc/UTC", "scheduled_at": "*/5 * * * *", "arguments": []}}
			}`, uuid.NewString(), uuid.NewString(), tc.Image)
			var response qovery.JobResponse
			require.NoError(t, json.Unmarshal([]byte(body), &response))

			j, err := newDomainJobFromQovery(&response, "", false, "")
			require.NoError(t, err)
			require.NotNil(t, j.Source.Image)
			assert.Equal(t, registryID, j.Source.Image.RegistryID)
			assert.Equal(t, "busybox", j.Source.Image.Name)
			assert.Equal(t, "1.36", j.Source.Image.Tag)
		})
	}
}

// TestNewDomainJobFromQovery_Keda guards that a job run by KEDA is read with its KEDA schedule
// and scalers, and that the settings left to KEDA's default stay unset.
func TestNewDomainJobFromQovery_Keda(t *testing.T) {
	t.Parallel()

	id, environmentID, scalerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	body := fmt.Sprintf(`{
		"id": %q, "created_at": "2026-01-01T00:00:00Z", "environment": {"id": %q},
		"maximum_cpu": 4000, "maximum_memory": 8192, "maximum_gpu": 0,
		"name": "orders-worker", "cpu": 500, "memory": 512, "gpu": 0, "auto_preview": false,
		"source": {"image": {"image_name": "busybox", "tag": "1.36", "registry": {"id": %q, "name": "Docker Hub", "url": "https://docker.io", "kind": "DOCKER_HUB"}}},
		"healthchecks": {}, "icon_uri": "app://qovery-console/cron-job", "service_type": "JOB", "job_type": "KEDA",
		"schedule": {"keda": {
			"arguments": ["consume"], "entrypoint": "/bin/worker",
			"polling_interval_seconds": 15, "max_replica_count": 10, "min_replica_count": 1,
			"scaling_strategy": "ACCURATE",
			"scalers": [{
				"id": %q, "created_at": "2026-01-01T00:00:00Z",
				"scaler_type": "rabbitmq", "enabled": true, "role": "PRIMARY",
				"config_yaml": "metadata:\n  queueName: orders\n",
				"trigger_authentication": {"id": %q, "created_at": "2026-01-01T00:00:00Z", "organization_id": "00000000-0000-0000-0000-000000000001", "name": "generated-auth", "config_yaml": "secretTargetRef: []\n"}
			}]
		}}
	}`, id, environmentID, uuid.NewString(), scalerID, uuid.NewString())
	var response qovery.JobResponse
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.NotNil(t, response.KedaJobResponse)

	assert.Equal(t, id, jobID(&response))
	assert.Equal(t, environmentID, jobEnvironmentID(&response))

	j, err := newDomainJobFromQovery(&response, "", false, "")
	require.NoError(t, err)
	assert.Equal(t, id, j.ID.String())
	assert.Nil(t, j.Schedule.CronJob)
	assert.Nil(t, j.Schedule.LifecycleType)
	assert.Nil(t, j.Schedule.OnStart)

	k := j.Schedule.Keda
	require.NotNil(t, k)
	assert.Equal(t, []string{"consume"}, k.Command.Arguments)
	assert.Equal(t, "/bin/worker", *k.Command.Entrypoint)
	assert.Equal(t, int32(15), *k.PollingIntervalSeconds)
	assert.Equal(t, int32(10), k.MaxReplicaCount)
	assert.Equal(t, int32(1), *k.MinReplicaCount)
	assert.Nil(t, k.SuccessfulJobsHistoryLimit)
	assert.Nil(t, k.FailedJobsHistoryLimit)
	assert.Equal(t, qovery.KEDAJOBSCALINGSTRATEGY_ACCURATE, *k.ScalingStrategy)
	assert.Nil(t, k.MultipleScalersCalculation)
	require.Len(t, k.Scalers, 1)
	assert.Equal(t, scalerID, k.Scalers[0].ID)
	assert.Equal(t, "rabbitmq", k.Scalers[0].ScalerType)
	assert.Equal(t, "metadata:\n  queueName: orders\n", k.Scalers[0].Config.ConfigYAML)
	require.NotNil(t, k.Scalers[0].TriggerAuth)
	assert.Equal(t, "generated-auth", k.Scalers[0].TriggerAuth.Name)
}

// TestNewQoveryJobRequestFromDomain_Keda guards the KEDA schedule request: the scaler id is sent
// so q-core updates the scaler in place, and the unset settings are sent as null so removing one
// from the config resets it to KEDA's default.
func TestNewQoveryJobRequestFromDomain_Keda(t *testing.T) {
	t.Parallel()

	scalerID := uuid.NewString()
	request := job.UpsertRepositoryRequest{
		Name: "orders-worker",
		Schedule: job.JobSchedule{Keda: &job.JobScheduleKeda{
			Command:                    execution_command.ExecutionCommand{Arguments: []string{"consume"}},
			PollingIntervalSeconds:     new(int32(30)),
			MaxReplicaCount:            4,
			MultipleScalersCalculation: new(qovery.KEDAMULTIPLESCALERSCALCULATION_SUM),
			Scalers: []autoscaling.Scaler{{
				ID:         scalerID,
				ScalerType: "rabbitmq",
				Enabled:    true,
				Role:       autoscaling.RolePrimary,
				Config:     autoscaling.Config{ConfigJSON: `{"queueName":"orders"}`},
			}},
		}},
	}

	req, err := newQoveryJobRequestFromDomain(request, nil)
	require.NoError(t, err)
	require.NotNil(t, req.Schedule)
	assert.Nil(t, req.Schedule.Cronjob)
	assert.Nil(t, req.Schedule.OnStart)
	require.NotNil(t, req.Schedule.Keda)

	raw, err := json.Marshal(req.Schedule.Keda)
	require.NoError(t, err)
	var keda map[string]any
	require.NoError(t, json.Unmarshal(raw, &keda))

	assert.Equal(t, []any{"consume"}, keda["arguments"])
	assert.Equal(t, float64(30), keda["polling_interval_seconds"])
	assert.Equal(t, float64(4), keda["max_replica_count"])
	assert.Equal(t, "SUM", keda["multiple_scalers_calculation"])
	for _, unset := range []string{"entrypoint", "min_replica_count", "successful_jobs_history_limit", "failed_jobs_history_limit", "scaling_strategy"} {
		value, sent := keda[unset]
		assert.True(t, sent, "%s should be sent", unset)
		assert.Nil(t, value, "%s should be null", unset)
	}

	scalers, ok := keda["scalers"].([]any)
	require.True(t, ok)
	require.Len(t, scalers, 1)
	scaler := scalers[0].(map[string]any)
	assert.Equal(t, scalerID, scaler["id"])
	assert.Equal(t, map[string]any{"queueName": "orders"}, scaler["config_json"])
}
