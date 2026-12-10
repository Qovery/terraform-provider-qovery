package qoveryapi

import (
	"time"

	"github.com/pkg/errors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/container"

	"github.com/google/uuid"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/autoscaling"
	"github.com/qovery/terraform-provider-qovery/internal/domain/docker"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
	"github.com/qovery/terraform-provider-qovery/internal/domain/git_repository"
	image "github.com/qovery/terraform-provider-qovery/internal/domain/image"
	"github.com/qovery/terraform-provider-qovery/internal/domain/port"

	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
)

type AggregateJobResponse struct {
	Id                  string
	EnvironmentId       string
	CreatedAt           time.Time
	UpdatedAt           *time.Time
	MaximumCpu          int32
	MaximumMemory       int32
	Name                string
	Description         *string
	IconUri             string
	Cpu                 int32
	Memory              int32
	EphemeralStorage    *int32
	MaxNbRestart        *int32
	MaxDurationSeconds  *int32
	AutoPreview         bool
	Port                qovery.NullableInt32
	Source              job.SourceResponse
	Healthchecks        qovery.Healthcheck
	AutoDeploy          *bool
	JobType             string
	ScheduleCron        *qovery.CronJobResponseAllOfSchedule
	ScheduleLifecycle   *qovery.LifecycleJobResponseAllOfSchedule
	ScheduleKeda        *qovery.JobKedaScheduleResponse
	AnnotationsGroupIds []string
	LabelsGroupIds      []string
}

func getAggregateJobResponse(jobResponse *qovery.JobResponse) AggregateJobResponse {
	source := job.SourceResponse{}
	switch {
	case jobResponse.CronJobResponse != nil:
		if jobResponse.CronJobResponse.Source.ContainerSourceResponseOneOf != nil {
			source.Image = &jobResponse.CronJobResponse.Source.ContainerSourceResponseOneOf.Image
		} else if jobResponse.CronJobResponse.Source.BaseJobResponseAllOfSourceOneOf != nil {
			source.Docker = &jobResponse.CronJobResponse.Source.BaseJobResponseAllOfSourceOneOf.Docker
		}

		annotations := make([]string, 0, len(jobResponse.CronJobResponse.AnnotationsGroups))
		for _, v := range jobResponse.CronJobResponse.AnnotationsGroups {
			annotations = append(annotations, v.Id)
		}

		labels := make([]string, 0, len(jobResponse.CronJobResponse.LabelsGroups))
		for _, v := range jobResponse.CronJobResponse.LabelsGroups {
			labels = append(labels, v.Id)
		}

		return AggregateJobResponse{
			Id:                  jobResponse.CronJobResponse.Id,
			EnvironmentId:       jobResponse.CronJobResponse.Environment.Id,
			CreatedAt:           jobResponse.CronJobResponse.CreatedAt,
			UpdatedAt:           jobResponse.CronJobResponse.UpdatedAt,
			MaximumCpu:          jobResponse.CronJobResponse.MaximumCpu,
			MaximumMemory:       jobResponse.CronJobResponse.MaximumMemory,
			Name:                jobResponse.CronJobResponse.Name,
			Description:         jobResponse.CronJobResponse.Description,
			IconUri:             jobResponse.CronJobResponse.IconUri,
			Cpu:                 jobResponse.CronJobResponse.Cpu,
			Memory:              jobResponse.CronJobResponse.Memory,
			EphemeralStorage:    jobResponse.CronJobResponse.EphemeralStorageInGib,
			MaxNbRestart:        jobResponse.CronJobResponse.MaxNbRestart,
			MaxDurationSeconds:  jobResponse.CronJobResponse.MaxDurationSeconds,
			AutoPreview:         jobResponse.CronJobResponse.AutoPreview,
			Port:                jobResponse.CronJobResponse.Port,
			Source:              source,
			Healthchecks:        jobResponse.CronJobResponse.Healthchecks,
			AutoDeploy:          jobResponse.CronJobResponse.AutoDeploy,
			ScheduleLifecycle:   nil,
			ScheduleCron:        &jobResponse.CronJobResponse.Schedule,
			AnnotationsGroupIds: annotations,
			LabelsGroupIds:      labels,
		}
	case jobResponse.LifecycleJobResponse != nil:
		if jobResponse.LifecycleJobResponse.Source.ContainerSourceResponseOneOf != nil {
			source.Image = &jobResponse.LifecycleJobResponse.Source.ContainerSourceResponseOneOf.Image
		} else if jobResponse.LifecycleJobResponse.Source.BaseJobResponseAllOfSourceOneOf != nil {
			source.Docker = &jobResponse.LifecycleJobResponse.Source.BaseJobResponseAllOfSourceOneOf.Docker
		}

		annotations := make([]string, 0, len(jobResponse.LifecycleJobResponse.AnnotationsGroups))
		for _, v := range jobResponse.LifecycleJobResponse.AnnotationsGroups {
			annotations = append(annotations, v.Id)
		}

		labels := make([]string, 0, len(jobResponse.LifecycleJobResponse.LabelsGroups))
		for _, v := range jobResponse.LifecycleJobResponse.LabelsGroups {
			labels = append(labels, v.Id)
		}

		return AggregateJobResponse{
			Id:                  jobResponse.LifecycleJobResponse.Id,
			EnvironmentId:       jobResponse.LifecycleJobResponse.Environment.Id,
			CreatedAt:           jobResponse.LifecycleJobResponse.CreatedAt,
			UpdatedAt:           jobResponse.LifecycleJobResponse.UpdatedAt,
			MaximumCpu:          jobResponse.LifecycleJobResponse.MaximumCpu,
			MaximumMemory:       jobResponse.LifecycleJobResponse.MaximumMemory,
			Name:                jobResponse.LifecycleJobResponse.Name,
			Description:         jobResponse.LifecycleJobResponse.Description,
			IconUri:             jobResponse.LifecycleJobResponse.IconUri,
			Cpu:                 jobResponse.LifecycleJobResponse.Cpu,
			Memory:              jobResponse.LifecycleJobResponse.Memory,
			EphemeralStorage:    jobResponse.LifecycleJobResponse.EphemeralStorageInGib,
			MaxNbRestart:        jobResponse.LifecycleJobResponse.MaxNbRestart,
			MaxDurationSeconds:  jobResponse.LifecycleJobResponse.MaxDurationSeconds,
			AutoPreview:         jobResponse.LifecycleJobResponse.AutoPreview,
			Port:                jobResponse.LifecycleJobResponse.Port,
			Source:              source,
			Healthchecks:        jobResponse.LifecycleJobResponse.Healthchecks,
			AutoDeploy:          jobResponse.LifecycleJobResponse.AutoDeploy,
			ScheduleCron:        nil,
			ScheduleLifecycle:   &jobResponse.LifecycleJobResponse.Schedule,
			AnnotationsGroupIds: annotations,
			LabelsGroupIds:      labels,
		}
	case jobResponse.KedaJobResponse != nil:
		if jobResponse.KedaJobResponse.Source.ContainerSourceResponseOneOf != nil {
			source.Image = &jobResponse.KedaJobResponse.Source.ContainerSourceResponseOneOf.Image
		} else if jobResponse.KedaJobResponse.Source.BaseJobResponseAllOfSourceOneOf != nil {
			source.Docker = &jobResponse.KedaJobResponse.Source.BaseJobResponseAllOfSourceOneOf.Docker
		}

		annotations := make([]string, 0, len(jobResponse.KedaJobResponse.AnnotationsGroups))
		for _, v := range jobResponse.KedaJobResponse.AnnotationsGroups {
			annotations = append(annotations, v.Id)
		}

		labels := make([]string, 0, len(jobResponse.KedaJobResponse.LabelsGroups))
		for _, v := range jobResponse.KedaJobResponse.LabelsGroups {
			labels = append(labels, v.Id)
		}

		return AggregateJobResponse{
			Id:                  jobResponse.KedaJobResponse.Id,
			EnvironmentId:       jobResponse.KedaJobResponse.Environment.Id,
			CreatedAt:           jobResponse.KedaJobResponse.CreatedAt,
			UpdatedAt:           jobResponse.KedaJobResponse.UpdatedAt,
			MaximumCpu:          jobResponse.KedaJobResponse.MaximumCpu,
			MaximumMemory:       jobResponse.KedaJobResponse.MaximumMemory,
			Name:                jobResponse.KedaJobResponse.Name,
			Description:         jobResponse.KedaJobResponse.Description,
			IconUri:             jobResponse.KedaJobResponse.IconUri,
			Cpu:                 jobResponse.KedaJobResponse.Cpu,
			Memory:              jobResponse.KedaJobResponse.Memory,
			EphemeralStorage:    jobResponse.KedaJobResponse.EphemeralStorageInGib,
			MaxNbRestart:        jobResponse.KedaJobResponse.MaxNbRestart,
			MaxDurationSeconds:  jobResponse.KedaJobResponse.MaxDurationSeconds,
			AutoPreview:         jobResponse.KedaJobResponse.AutoPreview,
			Port:                jobResponse.KedaJobResponse.Port,
			Source:              source,
			Healthchecks:        jobResponse.KedaJobResponse.Healthchecks,
			AutoDeploy:          jobResponse.KedaJobResponse.AutoDeploy,
			ScheduleKeda:        jobResponse.KedaJobResponse.Schedule.Keda,
			AnnotationsGroupIds: annotations,
			LabelsGroupIds:      labels,
		}
	}

	return AggregateJobResponse{Source: source}
}

// newDomainJobFromQovery converts a Qovery API JobResponse into the domain model job.Job.
func newDomainJobFromQovery(jobResponse *qovery.JobResponse, deploymentStageID string, isSkipped bool, advancedSettingsJson string) (*job.Job, error) {
	if jobResponse == nil {
		return nil, variable.ErrNilVariable
	}

	j := getAggregateJobResponse(jobResponse)

	var prt *port.NewPortParams = nil
	if j.Port.IsSet() {
		if rawPort := j.Port.Get(); rawPort != nil {
			prt = &port.NewPortParams{
				PortID:             uuid.New().String(),
				InternalPort:       *rawPort,
				PubliclyAccessible: false,
				Protocol:           port.ProtocolHTTP.String(),
			}
		}
	}

	var sourceImage *image.NewImageParams
	if j.Source.Image != nil {
		sourceImage = &image.NewImageParams{
			RegistryID: j.Source.Image.Registry.Id,
			Name:       j.Source.Image.ImageName,
			Tag:        j.Source.Image.Tag,
		}
	}

	var sourceDocker *docker.NewDockerParams
	if j.Source.Docker != nil {
		sourceDocker = &docker.NewDockerParams{
			GitRepository: git_repository.NewGitRepositoryParams{
				Url:        j.Source.Docker.GitRepository.Url,
				Branch:     j.Source.Docker.GitRepository.Branch,
				CommitID:   j.Source.Docker.GitRepository.DeployedCommitId,
				RootPath:   j.Source.Docker.GitRepository.RootPath,
				GitTokenId: j.Source.Docker.GitRepository.GitTokenId.Get(),
				Provider:   gitProviderPointer(j.Source.Docker.GitRepository.Provider),
			},
			DockerFilePath:         j.Source.Docker.DockerfilePath.Get(),
			DockerFileRaw:          j.Source.Docker.DockerfileRaw.Get(),
			DockerTargetBuildStage: j.Source.Docker.DockerTargetBuildStage.Get(),
		}
	}

	jobSource := job.NewJobSourceParams{
		Image:  sourceImage,
		Docker: sourceDocker,
	}

	var onStart *execution_command.NewExecutionCommandParams = nil
	var onStop *execution_command.NewExecutionCommandParams = nil
	var onDelete *execution_command.NewExecutionCommandParams = nil
	var cronJob *job.NewJobScheduleCronParams = nil
	var lifecycleType *qovery.JobLifecycleTypeEnum = nil
	if j.ScheduleLifecycle != nil {
		if j.ScheduleLifecycle.OnStart != nil {
			onStart = &execution_command.NewExecutionCommandParams{
				Entrypoint: j.ScheduleLifecycle.OnStart.Entrypoint,
				Arguments:  j.ScheduleLifecycle.OnStart.Arguments,
			}
		}
		if j.ScheduleLifecycle.OnStop != nil {
			onStop = &execution_command.NewExecutionCommandParams{
				Entrypoint: j.ScheduleLifecycle.OnStop.Entrypoint,
				Arguments:  j.ScheduleLifecycle.OnStop.Arguments,
			}
		}
		if j.ScheduleLifecycle.OnDelete != nil {
			onDelete = &execution_command.NewExecutionCommandParams{
				Entrypoint: j.ScheduleLifecycle.OnDelete.Entrypoint,
				Arguments:  j.ScheduleLifecycle.OnDelete.Arguments,
			}
		}

		lifecycleType = j.ScheduleLifecycle.LifecycleType
	}
	if j.ScheduleCron != nil {
		cronJob = &job.NewJobScheduleCronParams{
			Schedule: j.ScheduleCron.Cronjob.ScheduledAt,
			Command: execution_command.NewExecutionCommandParams{
				Entrypoint: j.ScheduleCron.Cronjob.Entrypoint,
				Arguments:  j.ScheduleCron.Cronjob.Arguments,
			},
		}
	}

	var keda *job.NewJobScheduleKedaParams = nil
	if j.ScheduleKeda != nil {
		scalers, err := autoscaling.ScalersFromQoveryResponse(j.ScheduleKeda.Scalers)
		if err != nil {
			return nil, err
		}
		pollingInterval := j.ScheduleKeda.PollingIntervalSeconds
		keda = &job.NewJobScheduleKedaParams{
			Command: execution_command.NewExecutionCommandParams{
				Entrypoint: j.ScheduleKeda.Entrypoint.Get(),
				Arguments:  j.ScheduleKeda.Arguments,
			},
			PollingIntervalSeconds:     &pollingInterval,
			MaxReplicaCount:            j.ScheduleKeda.MaxReplicaCount,
			MinReplicaCount:            j.ScheduleKeda.MinReplicaCount.Get(),
			SuccessfulJobsHistoryLimit: j.ScheduleKeda.SuccessfulJobsHistoryLimit.Get(),
			FailedJobsHistoryLimit:     j.ScheduleKeda.FailedJobsHistoryLimit.Get(),
			ScalingStrategy:            j.ScheduleKeda.ScalingStrategy.Get(),
			MultipleScalersCalculation: j.ScheduleKeda.MultipleScalersCalculation.Get(),
			Scalers:                    scalers,
		}
	}

	jobSchedule := job.NewJobScheduleParams{
		OnStart:       onStart,
		OnStop:        onStop,
		OnDelete:      onDelete,
		LifecycleType: lifecycleType,
		CronJob:       cronJob,
		Keda:          keda,
	}

	maxNbRestart := job.DefaultMaxNbRestart
	if j.MaxNbRestart != nil {
		maxNbRestart = int64(*j.MaxNbRestart)
	}

	maxDurationSeconds := job.DefaultMaxDurationSeconds
	if j.MaxDurationSeconds != nil {
		maxDurationSeconds = int64(*j.MaxDurationSeconds)
	}

	paramsMaxNbRestart := int32(maxNbRestart)
	paramsMaxDurationSeconds := int32(maxDurationSeconds)
	return job.NewJob(job.NewJobParams{
		JobID:                j.Id,
		EnvironmentID:        j.EnvironmentId,
		Name:                 j.Name,
		IconUri:              j.IconUri,
		AutoPreview:          j.AutoPreview,
		CPU:                  j.Cpu,
		Memory:               j.Memory,
		EphemeralStorage:     j.EphemeralStorage,
		MaxNbRestart:         &paramsMaxNbRestart,
		MaxDurationSeconds:   &paramsMaxDurationSeconds,
		Port:                 prt,
		Source:               jobSource,
		Schedule:             jobSchedule,
		DeploymentStageID:    deploymentStageID,
		IsSkipped:            isSkipped,
		AdvancedSettingsJson: advancedSettingsJson,
		AutoDeploy:           j.AutoDeploy,
		Healthchecks:         j.Healthchecks,
		AnnotationsGroupIds:  j.AnnotationsGroupIds,
		LabelsGroupIds:       j.LabelsGroupIds,
	})
}

// newQoveryJobRequestFromDomain takes the domain request job.UpsertRequest and turns it into a qovery.JobRequest to make the api call.
// cronTimezone is the timezone the cron job runs at in Qovery: nil on create, and the value read
// from the API on update, because q-core resets an omitted timezone to Etc/UTC.
func newQoveryJobRequestFromDomain(request job.UpsertRepositoryRequest, cronTimezone *string) (*qovery.JobRequest, error) {
	var docker *qovery.JobRequestAllOfSourceDocker = nil
	if request.Source.Docker != nil {
		provider, err := ResolveGitProvider(request.Source.Docker.GitRepository.Url, request.Source.Docker.GitRepository.Provider)
		if err != nil {
			return nil, errors.Wrap(err, job.ErrInvalidJobUpsertRequest.Error())
		}

		docker = &qovery.JobRequestAllOfSourceDocker{
			DockerfilePath:         *qovery.NewNullableString(request.Source.Docker.DockerFilePath),
			DockerfileRaw:          *qovery.NewNullableString(request.Source.Docker.DockerFileRaw),
			DockerTargetBuildStage: *qovery.NewNullableString(request.Source.Docker.DockerTargetBuildStage),
			GitRepository: &qovery.ApplicationGitRepositoryRequest{
				Url:        request.Source.Docker.GitRepository.Url,
				Branch:     request.Source.Docker.GitRepository.Branch,
				RootPath:   request.Source.Docker.GitRepository.RootPath,
				GitTokenId: *qovery.NewNullableString(request.Source.Docker.GitRepository.GitTokenId),
				Provider:   provider,
			},
		}
	}

	var image *qovery.JobRequestAllOfSourceImage = nil
	if request.Source.Image != nil {
		registryID := request.Source.Image.RegistryID
		image = &qovery.JobRequestAllOfSourceImage{
			ImageName:  &request.Source.Image.Name,
			Tag:        &request.Source.Image.Tag,
			RegistryId: &registryID,
		}
	}

	var scheduleOnStart *qovery.JobRequestAllOfScheduleOnStart = nil
	if request.Schedule.OnStart != nil {
		scheduleOnStart = &qovery.JobRequestAllOfScheduleOnStart{
			Arguments:  request.Schedule.OnStart.Arguments,
			Entrypoint: request.Schedule.OnStart.Entrypoint,
		}
	}

	var scheduleOnStop *qovery.JobRequestAllOfScheduleOnStart = nil // Note(benjaminch): open-api-generator reused the `onStart` for all types
	if request.Schedule.OnStop != nil {
		scheduleOnStop = &qovery.JobRequestAllOfScheduleOnStart{
			Arguments:  request.Schedule.OnStop.Arguments,
			Entrypoint: request.Schedule.OnStop.Entrypoint,
		}
	}

	var scheduleOnDelete *qovery.JobRequestAllOfScheduleOnStart = nil // Note(benjaminch): open-api-generator reused the `onStart` for all types
	if request.Schedule.OnDelete != nil {
		scheduleOnDelete = &qovery.JobRequestAllOfScheduleOnStart{
			Arguments:  request.Schedule.OnDelete.Arguments,
			Entrypoint: request.Schedule.OnDelete.Entrypoint,
		}
	}

	var scheduleCron *qovery.JobRequestAllOfScheduleCronjob = nil
	if request.Schedule.CronJob != nil {
		scheduleCron = &qovery.JobRequestAllOfScheduleCronjob{
			Arguments:   request.Schedule.CronJob.Command.Arguments,
			Entrypoint:  request.Schedule.CronJob.Command.Entrypoint,
			Timezone:    cronTimezone,
			ScheduledAt: request.Schedule.CronJob.Schedule,
		}
	}

	var scheduleKeda *qovery.JobKedaScheduleRequest = nil
	if k := request.Schedule.Keda; k != nil {
		scalers, err := autoscaling.ScalersToQoveryRequest(k.Scalers)
		if err != nil {
			return nil, errors.Wrap(err, job.ErrInvalidJobUpsertRequest.Error())
		}
		scheduleKeda = qovery.NewJobKedaScheduleRequest(k.MaxReplicaCount, scalers)
		scheduleKeda.Arguments = k.Command.Arguments
		scheduleKeda.Entrypoint = *qovery.NewNullableString(k.Command.Entrypoint)
		scheduleKeda.PollingIntervalSeconds = k.PollingIntervalSeconds
		// Sent as an explicit null when unset: q-core then leaves KEDA's default, so removing one resets it.
		scheduleKeda.MinReplicaCount = *qovery.NewNullableInt32(k.MinReplicaCount)
		scheduleKeda.SuccessfulJobsHistoryLimit = *qovery.NewNullableInt32(k.SuccessfulJobsHistoryLimit)
		scheduleKeda.FailedJobsHistoryLimit = *qovery.NewNullableInt32(k.FailedJobsHistoryLimit)
		scheduleKeda.ScalingStrategy = *qovery.NewNullableKedaJobScalingStrategy(k.ScalingStrategy)
		scheduleKeda.MultipleScalersCalculation = *qovery.NewNullableKedaMultipleScalersCalculation(k.MultipleScalersCalculation)
	}

	annotationsGroups, err := NewQoveryServiceAnnotationsGroupRequestFromDomain(request.AnnotationsGroupIds)
	if err != nil {
		return nil, errors.Wrap(err, container.ErrInvalidUpsertRequest.Error())
	}

	labelsGroups, err := NewQoveryServiceLabelsGroupRequestFromDomain(request.LabelsGroupIds)
	if err != nil {
		return nil, errors.Wrap(err, container.ErrInvalidUpsertRequest.Error())
	}

	return &qovery.JobRequest{
		Name:                  request.Name,
		IconUri:               request.IconUri,
		AutoPreview:           request.AutoPreview,
		Cpu:                   request.CPU,
		Memory:                request.Memory,
		EphemeralStorageInGib: request.EphemeralStorage,
		MaxNbRestart:          request.MaxNbRestart,
		MaxDurationSeconds:    request.MaxDurationSeconds,
		Port:                  *qovery.NewNullableInt32(request.Port),
		Source: &qovery.JobRequestAllOfSource{
			Docker: *qovery.NewNullableJobRequestAllOfSourceDocker(docker),
			Image:  *qovery.NewNullableJobRequestAllOfSourceImage(image),
		},
		Schedule: &qovery.JobRequestAllOfSchedule{
			OnStart:       scheduleOnStart,
			OnStop:        scheduleOnStop,
			OnDelete:      scheduleOnDelete,
			LifecycleType: request.Schedule.LifecycleType,
			Cronjob:       scheduleCron,
			Keda:          scheduleKeda,
		},
		AutoDeploy:        request.AutoDeploy,
		Healthchecks:      request.Healthchecks,
		AnnotationsGroups: annotationsGroups,
		LabelsGroups:      labelsGroups,
		BuildSettings:     request.BuildSettings,
	}, nil
}
