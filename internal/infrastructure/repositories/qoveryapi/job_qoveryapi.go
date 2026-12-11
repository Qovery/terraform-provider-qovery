package qoveryapi

import (
	"context"

	"github.com/google/uuid"

	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain"
	"github.com/qovery/terraform-provider-qovery/internal/domain/advanced_settings"
	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
)

// Ensure jobQoveryAPI defined types fully satisfy the job.Repository interface.
var _ job.Repository = jobQoveryAPI{}

// jobQoveryAPI implements the interface job.Repository.
type jobQoveryAPI struct {
	client *qovery.APIClient
}

// newJobQoveryAPI return a new instance of a job.Repository that uses Qovery's API.
func newJobQoveryAPI(client *qovery.APIClient) (job.Repository, error) {
	if client == nil {
		return nil, ErrInvalidQoveryAPIClient
	}

	return &jobQoveryAPI{
		client: client,
	}, nil
}

// Create calls Qovery's API to create a job for an organization using the given organizationID and request.
func (c jobQoveryAPI) Create(ctx context.Context, environmentID string, request job.UpsertRepositoryRequest) (*job.Job, error) {
	req, err := newQoveryJobRequestFromDomain(request, nil)
	if err != nil {
		return nil, errors.Wrap(err, job.ErrInvalidJobUpsertRequest.Error())
	}

	newJob, resp, err := c.client.JobsAPI.
		CreateJob(ctx, environmentID).
		JobRequest(*req).
		Execute()
	if err != nil || resp.StatusCode >= 400 {
		return nil, apierrors.NewCreateAPIError(apierrors.APIResourceJob, request.Name, resp, err)
	}

	newJobId := jobID(newJob)

	// The job exists in Qovery from here on. partial carries what is already known about
	// it, so that a failure in any of the calls below still reaches the Terraform state.
	// Dropping it would orphan the job and make every later apply fail with "a job named
	// X already exists".
	partial, partialErr := newDomainJobFromQovery(newJob, request.DeploymentStageID, request.IsSkipped, request.AdvancedSettingsJson)
	if partialErr != nil {
		// The response cannot be represented as a domain job, but the job does exist. Fall
		// back to its identifiers: writing the ID is the whole point here.
		partial = identityOnlyJob(newJob, environmentID)
	}

	// Attach job to deployment stage
	if len(request.DeploymentStageID) > 0 {
		response, err := attachServiceToDeploymentStage(ctx, c.client, request.DeploymentStageID, newJobId, request.IsSkipped)
		if err != nil || (response != nil && response.StatusCode >= 400) {
			return partial, apierrors.NewCreateAPIError(apierrors.APIResourceJob, request.Name, response, err)
		}
	}

	// Update advanced settings
	err = advanced_settings.NewServiceAdvancedSettingsService(c.client.GetConfig()).UpdateServiceAdvancedSettings(ctx, domain.JOB, newJobId, request.AdvancedSettingsJson)
	if err != nil {
		return partial, apierrors.NewCreateAPIError(apierrors.APIResourceJob, request.Name, nil, err)
	}

	// Get job deployment stage
	deploymentStage, resp, err := c.client.DeploymentStageMainCallsAPI.GetServiceDeploymentStage(ctx, newJobId).Execute()
	if err != nil || (resp != nil && resp.StatusCode >= 400) {
		return partial, apierrors.NewCreateAPIError(apierrors.APIResourceJob, newJobId, resp, err)
	}

	newJobDomain, err := newDomainJobFromQovery(newJob, deploymentStage.Id, getServiceIsSkipped(deploymentStage, newJobId), request.AdvancedSettingsJson)
	if err != nil {
		// Every call succeeded but the response still cannot be converted. The job exists,
		// so hand back the fallback rather than losing it to the state.
		return partial, err
	}

	return newJobDomain, nil
}

// Get calls Qovery's API to retrieve a job using the given jobID.
func (c jobQoveryAPI) Get(ctx context.Context, jobID string, advancedSettingsJsonFromState string, isTriggeredFromImport bool) (*job.Job, error) {
	job, resp, err := c.client.JobMainCallsAPI.
		GetJob(ctx, jobID).
		Execute()
	if err != nil || resp.StatusCode >= 400 {
		return nil, apierrors.NewReadAPIError(apierrors.APIResourceJob, jobID, resp, err)
	}

	// Get job deployment stage
	deploymentStage, resp, err := c.client.DeploymentStageMainCallsAPI.GetServiceDeploymentStage(ctx, jobID).Execute()
	if err != nil || (resp != nil && resp.StatusCode >= 400) {
		return nil, apierrors.NewReadAPIError(apierrors.APIResourceJob, jobID, resp, err)
	}

	advancedSettingsAsJson, err := advanced_settings.NewServiceAdvancedSettingsService(c.client.GetConfig()).ReadServiceAdvancedSettings(ctx, domain.JOB, jobID, jobEnvironmentID(job), advancedSettingsJsonFromState, isTriggeredFromImport)
	if err != nil {
		return nil, apierrors.NewReadAPIError(apierrors.APIResourceJob, jobID, nil, err)
	}

	jobDomain, err := newDomainJobFromQovery(job, deploymentStage.Id, getServiceIsSkipped(deploymentStage, jobID), *advancedSettingsAsJson)
	if err != nil {
		return nil, err
	}
	jobDomain.BuildSettings = jobBuildSettings(job)
	return jobDomain, nil
}

// Update calls Qovery's API to update a job using the given jobID and request.
func (c jobQoveryAPI) Update(ctx context.Context, jobID string, request job.UpsertRepositoryRequest) (*job.Job, error) {
	var cronTimezone *string
	if request.Schedule.CronJob != nil {
		// The provider does not manage the cron timezone, and q-core resets an omitted one to
		// Etc/UTC: resend the timezone the job runs at.
		current, resp, err := c.client.JobMainCallsAPI.
			GetJob(ctx, jobID).
			Execute()
		if err != nil || resp.StatusCode >= 400 {
			return nil, apierrors.NewUpdateAPIError(apierrors.APIResourceJob, jobID, resp, err)
		}
		if current.CronJobResponse != nil {
			cronTimezone = &current.CronJobResponse.Schedule.Cronjob.Timezone
		}
	}

	req, err := newQoveryJobRequestFromDomain(request, cronTimezone)
	if err != nil {
		return nil, errors.Wrap(err, job.ErrInvalidJobUpsertRequest.Error())
	}

	// The edit checks the new cpu and memory against the stored limits: store raised limits first.
	err = advanced_settings.NewServiceAdvancedSettingsService(c.client.GetConfig()).RaiseResourceLimitsBeforeRequestUpdate(ctx, domain.JOB, jobID, request.AdvancedSettingsJson, request.CPU, request.Memory)
	if err != nil {
		return nil, apierrors.NewUpdateAPIError(apierrors.APIResourceJob, jobID, nil, err)
	}

	job, resp, err := c.client.JobMainCallsAPI.
		EditJob(ctx, jobID).
		JobRequest(*req).
		Execute()
	if err != nil || resp.StatusCode >= 400 {
		return nil, apierrors.NewUpdateAPIError(apierrors.APIResourceJob, jobID, resp, err)
	}

	// Attach job to deployment stage
	if len(request.DeploymentStageID) > 0 {
		response, err := attachServiceToDeploymentStage(ctx, c.client, request.DeploymentStageID, jobID, request.IsSkipped)
		if err != nil || (response != nil && response.StatusCode >= 400) {
			return nil, apierrors.NewUpdateAPIError(apierrors.APIResourceJob, request.Name, response, err)
		}
	}

	// Update advanced settings
	err = advanced_settings.NewServiceAdvancedSettingsService(c.client.GetConfig()).UpdateServiceAdvancedSettings(ctx, domain.JOB, jobID, request.AdvancedSettingsJson)
	if err != nil {
		return nil, apierrors.NewCreateAPIError(apierrors.APIResourceJob, request.Name, nil, err)
	}

	// Get job deployment stage
	deploymentStage, resp, err := c.client.DeploymentStageMainCallsAPI.GetServiceDeploymentStage(ctx, jobID).Execute()
	if err != nil || (resp != nil && resp.StatusCode >= 400) {
		return nil, apierrors.NewCreateAPIError(apierrors.APIResourceJob, jobID, resp, err)
	}

	return newDomainJobFromQovery(job, deploymentStage.Id, getServiceIsSkipped(deploymentStage, jobID), request.AdvancedSettingsJson)
}

// Delete calls Qovery's API to deletes a job using the given jobID.
func (c jobQoveryAPI) Delete(ctx context.Context, jobID string) error {
	_, resp, err := c.client.JobMainCallsAPI.
		GetJob(ctx, jobID).
		Execute()
	if err != nil || resp.StatusCode >= 400 {
		if resp.StatusCode == 404 {
			// if the job is not found, then it has already been deleted
			return nil
		}
		return apierrors.NewDeleteAPIError(apierrors.APIResourceJob, jobID, resp, err)
	}

	resp, err = c.client.JobMainCallsAPI.
		DeleteJob(ctx, jobID).
		Execute()
	if err != nil || resp.StatusCode >= 300 {
		return apierrors.NewDeleteAPIError(apierrors.APIResourceJob, jobID, resp, err)
	}

	return nil
}

func jobID(j *qovery.JobResponse) string {
	switch {
	case j == nil:
		return ""
	case j.CronJobResponse != nil:
		return j.CronJobResponse.Id
	case j.LifecycleJobResponse != nil:
		return j.LifecycleJobResponse.Id
	case j.KedaJobResponse != nil:
		return j.KedaJobResponse.Id
	default:
		return ""
	}
}

func jobEnvironmentID(j *qovery.JobResponse) string {
	switch {
	case j == nil:
		return ""
	case j.CronJobResponse != nil:
		return j.CronJobResponse.Environment.Id
	case j.LifecycleJobResponse != nil:
		return j.LifecycleJobResponse.Environment.Id
	case j.KedaJobResponse != nil:
		return j.KedaJobResponse.Environment.Id
	default:
		return ""
	}
}

func jobBuildSettings(j *qovery.JobResponse) *qovery.BuildSettings {
	switch {
	case j == nil:
		return nil
	case j.CronJobResponse != nil:
		return j.CronJobResponse.BuildSettings
	case j.LifecycleJobResponse != nil:
		return j.LifecycleJobResponse.BuildSettings
	case j.KedaJobResponse != nil:
		return j.KedaJobResponse.BuildSettings
	default:
		return nil
	}
}

// identityOnlyJob is the last resort when a freshly created job cannot be converted from
// its API response — job.NewJob validates the schedule and source the API returned, which
// can reject a response the server itself accepted. Only the identifiers matter: the
// resource layer needs the ID in the Terraform state so the job gets tainted and replaced
// rather than orphaned. Returns nil when even the identifiers make no sense.
func identityOnlyJob(j *qovery.JobResponse, requestedEnvironmentID string) *job.Job {
	if j == nil {
		return nil
	}

	var id, environment, name string
	switch {
	case j.CronJobResponse != nil:
		id, environment, name = j.CronJobResponse.Id, j.CronJobResponse.Environment.Id, j.CronJobResponse.Name
	case j.LifecycleJobResponse != nil:
		id, environment, name = j.LifecycleJobResponse.Id, j.LifecycleJobResponse.Environment.Id, j.LifecycleJobResponse.Name
	case j.KedaJobResponse != nil:
		id, environment, name = j.KedaJobResponse.Id, j.KedaJobResponse.Environment.Id, j.KedaJobResponse.Name
	default:
		return nil
	}

	jobID, err := uuid.Parse(id)
	if err != nil {
		return nil
	}

	// Prefer the environment the response reports, but fall back to the one the create was
	// aimed at: a response missing or mangling its environment reference must not cost us
	// the whole entity.
	environmentID, err := uuid.Parse(environment)
	if err != nil {
		environmentID, err = uuid.Parse(requestedEnvironmentID)
		if err != nil {
			return nil
		}
	}

	return &job.Job{
		ID:            jobID,
		EnvironmentID: environmentID,
		Name:          name,
	}
}
