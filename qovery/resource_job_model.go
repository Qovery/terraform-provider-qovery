package qovery

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/deploymentrestriction"
	"github.com/qovery/terraform-provider-qovery/internal/domain/docker"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
	"github.com/qovery/terraform-provider-qovery/internal/domain/image"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
)

type JobSource struct {
	Image  *Image  `tfsdk:"image"`
	Docker *Docker `tfsdk:"docker"`
}

func (s JobSource) toUpsertRequest() job.Source {
	var img *image.Image = nil
	if s.Image != nil {
		img = s.Image.toUpsertRequest()
	}

	var dkr *docker.Docker = nil
	if s.Docker != nil {
		dkr = s.Docker.toUpsertRequest()
	}

	return job.Source{
		Image:  img,
		Docker: dkr,
	}
}

func JobSourceFromDomainJobSource(j job.Source, state *JobSource) JobSource {
	var dkr *Docker = nil
	if j.Docker != nil {
		var priorProvider *string
		if state != nil && state.Docker != nil {
			priorProvider = ToStringPointer(state.Docker.GitRepository.Provider)
		}

		dkr = &Docker{
			GitRepository: GitRepository{
				Url:        FromString(j.Docker.GitRepository.Url),
				Branch:     FromStringPointer(j.Docker.GitRepository.Branch),
				RootPath:   jobRootPathFromAPI(j.Docker.GitRepository.RootPath),
				GitTokenId: FromStringPointer(j.Docker.GitRepository.GitTokenId),
				Provider:   FromStringPointer(gitProviderFromDomain(j.Docker.GitRepository.Url, j.Docker.GitRepository.Provider, priorProvider)),
			},
			DockerFilePath:         FromStringPointer(j.Docker.DockerFilePath),
			DockerfileRaw:          FromStringPointer(j.Docker.DockerFileRaw),
			DockerTargetBuildStage: FromStringPointer(j.Docker.DockerTargetBuildStage),
		}
	}

	var img *Image = nil
	if j.Image != nil {
		img = &Image{
			RegistryID: FromString(j.Image.RegistryID),
			Name:       FromString(j.Image.Name),
			Tag:        FromString(j.Image.Tag),
		}
	}

	return JobSource{
		Docker: dkr,
		Image:  img,
	}
}

// jobRootPathFromAPI reads source.docker.git_repository.root_path. The engine builds "" and "/"
// from the same context with the same image tag (engine lib-engine/src/io_models/mod.rs), so an
// API "" reads as "/", the schema default, without depending on the state: writing "/" back to
// q-core would only mark the job out of date. The schema rejects "" in the configuration, which
// this mapping would otherwise report as an inconsistent result after apply.
func jobRootPathFromAPI(v *string) types.String {
	if v == nil || *v == "" {
		return types.StringValue(jobRootPathDefault)
	}
	return FromString(*v)
}

type JobSchedule struct {
	OnStart       *ExecutionCommand `tfsdk:"on_start"`
	OnStop        *ExecutionCommand `tfsdk:"on_stop"`
	OnDelete      *ExecutionCommand `tfsdk:"on_delete"`
	LifecycleType types.String      `tfsdk:"lifecycle_type"`
	CronJob       *JobScheduleCron  `tfsdk:"cronjob"`
	Keda          *JobScheduleKeda  `tfsdk:"keda"`
}

func (s JobSchedule) toUpsertRequest() job.JobSchedule {
	var onStart *execution_command.ExecutionCommand = nil
	if s.OnStart != nil {
		args := make([]string, len(s.OnStart.Arguments))
		for i, arg := range s.OnStart.Arguments {
			args[i] = ToString(arg)
		}
		onStart = &execution_command.ExecutionCommand{
			Entrypoint: ToStringPointer(s.OnStart.Entrypoint),
			Arguments:  args,
		}
	}

	var onStop *execution_command.ExecutionCommand = nil
	if s.OnStop != nil {
		args := make([]string, len(s.OnStop.Arguments))
		for i, arg := range s.OnStop.Arguments {
			args[i] = ToString(arg)
		}
		onStop = &execution_command.ExecutionCommand{
			Entrypoint: ToStringPointer(s.OnStop.Entrypoint),
			Arguments:  args,
		}
	}

	var onDelete *execution_command.ExecutionCommand = nil
	if s.OnDelete != nil {
		args := make([]string, len(s.OnDelete.Arguments))
		for i, arg := range s.OnDelete.Arguments {
			args[i] = ToString(arg)
		}
		onDelete = &execution_command.ExecutionCommand{
			Entrypoint: ToStringPointer(s.OnDelete.Entrypoint),
			Arguments:  args,
		}
	}

	var scheduledAt *job.JobScheduleCron = nil
	if s.CronJob != nil {
		s := s.CronJob.toUpsertRequest()
		scheduledAt = &s
	}

	var lifecycleType *qovery.JobLifecycleTypeEnum = nil
	if !s.LifecycleType.IsNull() {
		lfType, _ := qovery.NewJobLifecycleTypeEnumFromValue(ToString(s.LifecycleType))
		lifecycleType = lfType
	}

	var keda *job.JobScheduleKeda = nil
	if s.Keda != nil {
		k := s.Keda.toUpsertRequest()
		keda = &k
	}

	return job.JobSchedule{
		OnStart:       onStart,
		OnStop:        onStop,
		OnDelete:      onDelete,
		LifecycleType: lifecycleType,
		CronJob:       scheduledAt,
		Keda:          keda,
	}
}

// argumentsFromDomain converts domain arguments to their terraform representation
// while preserving the prior plan/state null-vs-empty shape when the domain returns
// no arguments. An empty (non-nil) slice maps to an empty list and a nil slice maps to
// null. Without this, an empty list declared in the config flips to null after apply
// (and an omitted/null list would flip to an empty list), breaking Terraform's
// post-apply consistency check.
func argumentsFromDomain(domainArgs []string, priorArgs []types.String) []types.String {
	if len(domainArgs) > 0 {
		args := make([]types.String, len(domainArgs))
		for i, arg := range domainArgs {
			args[i] = FromString(arg)
		}
		return args
	}
	if priorArgs == nil {
		return nil
	}
	return []types.String{}
}

func JobScheduleFromDomainJobSchedule(s job.JobSchedule, state *JobSchedule) JobSchedule {
	var onStart *ExecutionCommand = nil
	if s.OnStart != nil {
		priorEntrypoint := types.StringNull()
		var priorArgs []types.String
		if state != nil && state.OnStart != nil {
			priorEntrypoint = state.OnStart.Entrypoint
			priorArgs = state.OnStart.Arguments
		}
		onStart = &ExecutionCommand{
			Entrypoint: optionalStringFromAPI(priorEntrypoint, s.OnStart.Entrypoint),
			Arguments:  argumentsFromDomain(s.OnStart.Arguments, priorArgs),
		}
	}

	var onStop *ExecutionCommand = nil
	if s.OnStop != nil {
		priorEntrypoint := types.StringNull()
		var priorArgs []types.String
		if state != nil && state.OnStop != nil {
			priorEntrypoint = state.OnStop.Entrypoint
			priorArgs = state.OnStop.Arguments
		}
		onStop = &ExecutionCommand{
			Entrypoint: optionalStringFromAPI(priorEntrypoint, s.OnStop.Entrypoint),
			Arguments:  argumentsFromDomain(s.OnStop.Arguments, priorArgs),
		}
	}

	var onDelete *ExecutionCommand = nil
	if s.OnDelete != nil {
		priorEntrypoint := types.StringNull()
		var priorArgs []types.String
		if state != nil && state.OnDelete != nil {
			priorEntrypoint = state.OnDelete.Entrypoint
			priorArgs = state.OnDelete.Arguments
		}
		onDelete = &ExecutionCommand{
			Entrypoint: optionalStringFromAPI(priorEntrypoint, s.OnDelete.Entrypoint),
			Arguments:  argumentsFromDomain(s.OnDelete.Arguments, priorArgs),
		}
	}

	var cronJob *JobScheduleCron = nil
	if s.CronJob != nil {
		var priorCron *JobScheduleCron
		if state != nil {
			priorCron = state.CronJob
		}
		c := JobScheduleCronFromDomainJobScheduleCron(*s.CronJob, priorCron)
		cronJob = &c
	}

	var keda *JobScheduleKeda = nil
	if s.Keda != nil {
		var priorKeda *JobScheduleKeda
		if state != nil {
			priorKeda = state.Keda
		}
		k := JobScheduleKedaFromDomainJobScheduleKeda(*s.Keda, priorKeda)
		keda = &k
	}

	var lifecycleType types.String
	if s.LifecycleType == nil {
		lifecycleType = types.StringNull()
	} else {
		lifecycleType = FromString(string(*s.LifecycleType))
	}
	return JobSchedule{
		OnStart:       onStart,
		OnStop:        onStop,
		OnDelete:      onDelete,
		LifecycleType: lifecycleType,
		CronJob:       cronJob,
		Keda:          keda,
	}
}

type JobScheduleCron struct {
	Command  ExecutionCommand `tfsdk:"command"`
	Schedule types.String     `tfsdk:"schedule"`
}

func (s JobScheduleCron) toUpsertRequest() job.JobScheduleCron {
	args := make([]string, len(s.Command.Arguments))
	for i, arg := range s.Command.Arguments {
		args[i] = ToString(arg)
	}

	return job.JobScheduleCron{
		Command: execution_command.ExecutionCommand{
			Entrypoint: ToStringPointer(s.Command.Entrypoint),
			Arguments:  args,
		},
		Schedule: s.Schedule.ValueString(),
	}
}

func JobScheduleCronFromDomainJobScheduleCron(s job.JobScheduleCron, state *JobScheduleCron) JobScheduleCron {
	priorEntrypoint := types.StringNull()
	var priorArgs []types.String
	if state != nil {
		priorEntrypoint = state.Command.Entrypoint
		priorArgs = state.Command.Arguments
	}

	return JobScheduleCron{
		Schedule: FromString(s.Schedule),
		Command: ExecutionCommand{
			Entrypoint: optionalStringFromAPI(priorEntrypoint, s.Command.Entrypoint),
			Arguments:  argumentsFromDomain(s.Command.Arguments, priorArgs),
		},
	}
}

type Job struct {
	ID                           types.String  `tfsdk:"id"`
	EnvironmentID                types.String  `tfsdk:"environment_id"`
	Name                         types.String  `tfsdk:"name"`
	IconUri                      types.String  `tfsdk:"icon_uri"`
	CPU                          types.Int64   `tfsdk:"cpu"`
	Memory                       types.Int64   `tfsdk:"memory"`
	EphemeralStorage             types.Int64   `tfsdk:"ephemeral_storage"`
	MaxDurationSeconds           types.Int64   `tfsdk:"max_duration_seconds"`
	MaxNbRestart                 types.Int64   `tfsdk:"max_nb_restart"`
	AutoPreview                  types.Bool    `tfsdk:"auto_preview"`
	Source                       *JobSource    `tfsdk:"source"`
	Schedule                     *JobSchedule  `tfsdk:"schedule"`
	HealthChecks                 *HealthChecks `tfsdk:"healthchecks"`
	BuiltInEnvironmentVariables  types.List    `tfsdk:"built_in_environment_variables"`
	EnvironmentVariables         types.Set     `tfsdk:"environment_variables"`
	EnvironmentVariableAliases   types.Set     `tfsdk:"environment_variable_aliases"`
	EnvironmentVariableOverrides types.Set     `tfsdk:"environment_variable_overrides"`
	Secrets                      types.List    `tfsdk:"secrets"`
	SecretAliases                types.Set     `tfsdk:"secret_aliases"`
	SecretOverrides              types.Set     `tfsdk:"secret_overrides"`
	EnvironmentVariableFiles     types.Set     `tfsdk:"environment_variable_files"`
	SecretFiles                  types.Set     `tfsdk:"secret_files"`
	ExternalSecrets              types.Set     `tfsdk:"external_secrets"`
	ExternalSecretFiles          types.Set     `tfsdk:"external_secret_files"`
	Port                         types.Int64   `tfsdk:"port"`
	DeploymentStageId            types.String  `tfsdk:"deployment_stage_id"`
	IsSkipped                    types.Bool    `tfsdk:"is_skipped"`
	AdvancedSettingsJson         types.String  `tfsdk:"advanced_settings_json"`
	AutoDeploy                   types.Bool    `tfsdk:"auto_deploy"`
	DeploymentRestrictions       types.Set     `tfsdk:"deployment_restrictions"`
	AnnotationsGroupIds          types.Set     `tfsdk:"annotations_group_ids"`
	LabelssGroupIds              types.Set     `tfsdk:"labels_group_ids"`
	BuildSettings                types.Object  `tfsdk:"build_settings"`
}

func (j Job) EnvironmentVariableList() EnvironmentVariableList {
	return toEnvironmentVariableList(j.EnvironmentVariables)
}

func (j Job) EnvironmentVariableAliasesList() EnvironmentVariableList {
	return toEnvironmentVariableList(j.EnvironmentVariableAliases)
}

func (j Job) EnvironmentVariableOverridesList() EnvironmentVariableList {
	return toEnvironmentVariableList(j.EnvironmentVariableOverrides)
}

func (j Job) BuiltInEnvironmentVariableList() EnvironmentVariableList {
	return toEnvironmentVariableListFromTerraformList(j.BuiltInEnvironmentVariables)
}

func (j Job) SecretList() SecretList {
	return ToSecretList(j.Secrets)
}

func (j Job) SecretAliasesList() SecretList {
	return ToSecretList(j.SecretAliases)
}

func (j Job) SecretOverridesList() SecretList {
	return ToSecretList(j.SecretOverrides)
}

func (j Job) EnvironmentVariableFileList() EnvironmentVariableFileList {
	return toEnvironmentVariableFileList(j.EnvironmentVariableFiles)
}

func (j Job) SecretFileList() SecretFileList {
	return toSecretFileList(j.SecretFiles)
}

func (j Job) ExternalSecretList() ExternalSecretList {
	return toExternalSecretList(j.ExternalSecrets)
}

func (j Job) ExternalSecretFileList() ExternalSecretFileList {
	return toExternalSecretFileList(j.ExternalSecretFiles)
}

func (j Job) DeploymentRestrictionDiff(deploymentRestrictionsState *types.Set) (*deploymentrestriction.ServiceDeploymentRestrictionsDiff, error) {
	return deploymentrestriction.ToDeploymentRestrictionDiff(j.DeploymentRestrictions, deploymentRestrictionsState)
}

// toUpsertServiceRequest builds the request from the plan, state is nil on create.
// secretValuesWo holds the secrets[].value_wo read from the config.
func (j Job) toUpsertServiceRequest(state *Job, secretValuesWo writeOnlySecretValues) (*job.UpsertServiceRequest, error) {
	var stateEnvironmentVariables EnvironmentVariableList
	var stateEnvironmentVariableAliases EnvironmentVariableList
	var stateEnvironmentVariableOverrides EnvironmentVariableList
	var stateEnvironmentVariableFiles EnvironmentVariableFileList
	var stateSecrets SecretList
	var stateSecretAliases SecretList
	var stateSecretOverrides SecretList
	var stateSecretFiles SecretFileList
	var stateDeploymentRestrictions types.Set
	var stateExternalSecrets ExternalSecretList
	var stateExternalSecretFiles ExternalSecretFileList
	stateBuildSettings := types.ObjectNull(buildSettingsAttrTypes)

	if state != nil {
		stateEnvironmentVariables = state.EnvironmentVariableList()
		stateEnvironmentVariableAliases = state.EnvironmentVariableAliasesList()
		stateEnvironmentVariableOverrides = state.EnvironmentVariableOverridesList()
		stateEnvironmentVariableFiles = state.EnvironmentVariableFileList()
		stateSecrets = state.SecretList()
		stateSecretAliases = state.SecretAliasesList()
		stateSecretOverrides = state.SecretOverridesList()
		stateSecretFiles = state.SecretFileList()
		stateDeploymentRestrictions = state.DeploymentRestrictions
		stateExternalSecrets = state.ExternalSecretList()
		stateExternalSecretFiles = state.ExternalSecretFileList()
		stateBuildSettings = state.BuildSettings
	}

	deploymentRestrictionsDiff, err := j.DeploymentRestrictionDiff(&stateDeploymentRestrictions)
	if err != nil {
		return nil, err
	}

	jobUpsertRequest := j.toUpsertRepositoryRequest()
	jobUpsertRequest.BuildSettings = buildSettingsRequest(j.BuildSettings, stateBuildSettings)

	return &job.UpsertServiceRequest{
		JobUpsertRequest:             jobUpsertRequest,
		EnvironmentVariables:         j.EnvironmentVariableList().diffRequest(stateEnvironmentVariables),
		EnvironmentVariableAliases:   j.EnvironmentVariableAliasesList().diffRequest(stateEnvironmentVariableAliases),
		EnvironmentVariableOverrides: j.EnvironmentVariableOverridesList().diffRequest(stateEnvironmentVariableOverrides),
		EnvironmentVariableFiles:     j.EnvironmentVariableFileList().diffRequest(stateEnvironmentVariableFiles),
		Secrets:                      j.SecretList().diffRequest(stateSecrets, secretValuesWo),
		SecretAliases:                j.SecretAliasesList().diffRequest(stateSecretAliases, nil),
		SecretOverrides:              j.SecretOverridesList().diffRequest(stateSecretOverrides, nil),
		SecretFiles:                  j.SecretFileList().diffRequest(stateSecretFiles),
		ExternalSecrets:              j.ExternalSecretList().diffRequest(stateExternalSecrets),
		ExternalSecretFiles:          j.ExternalSecretFileList().diffRequest(stateExternalSecretFiles),
		DeploymentRestrictionsDiff:   *deploymentRestrictionsDiff,
	}, nil
}

func (j Job) toUpsertRepositoryRequest() job.UpsertRepositoryRequest {
	annotationsGroupIds := make([]string, 0, len(j.AnnotationsGroupIds.Elements()))
	for _, id := range j.AnnotationsGroupIds.Elements() {
		id := id.(types.String)
		annotationsGroupIds = append(annotationsGroupIds, id.ValueString())
	}

	labelsGroupIds := make([]string, 0, len(j.LabelssGroupIds.Elements()))
	for _, id := range j.LabelssGroupIds.Elements() {
		id := id.(types.String)
		labelsGroupIds = append(labelsGroupIds, id.ValueString())
	}

	return job.UpsertRepositoryRequest{
		Name:                 ToString(j.Name),
		IconUri:              ToStringPointer(j.IconUri),
		AutoPreview:          ToBoolPointer(j.AutoPreview),
		CPU:                  ToInt32Pointer(j.CPU),
		Memory:               ToInt32Pointer(j.Memory),
		EphemeralStorage:     ToInt32Pointer(j.EphemeralStorage),
		MaxNbRestart:         ToInt32Pointer(j.MaxNbRestart),
		MaxDurationSeconds:   ToInt32Pointer(j.MaxDurationSeconds),
		DeploymentStageID:    ToString(j.DeploymentStageId),
		IsSkipped:            ToBool(j.IsSkipped),
		Port:                 ToInt64Pointer(j.Port),
		Healthchecks:         j.HealthChecks.toHealthchecksRequest(),
		Source:               j.Source.toUpsertRequest(),
		Schedule:             j.Schedule.toUpsertRequest(),
		AdvancedSettingsJson: ToString(j.AdvancedSettingsJson),
		AutoDeploy:           *qovery.NewNullableBool(ToBoolPointer(j.AutoDeploy)),
		AnnotationsGroupIds:  annotationsGroupIds,
		LabelsGroupIds:       labelsGroupIds,
	}
}

func convertDomainJobToJob(ctx context.Context, state Job, job *job.Job) Job {
	var prt *int32 = nil
	if job.Port != nil {
		prt = &job.Port.InternalPort
	}

	source := JobSourceFromDomainJobSource(job.Source, state.Source)
	schedule := JobScheduleFromDomainJobSchedule(job.Schedule, state.Schedule)

	healthchecks := convertHealthchecksResponseToDomain(job.HealthChecks)
	return Job{
		ID:                           FromString(job.ID.String()),
		EnvironmentID:                FromString(job.EnvironmentID.String()),
		Name:                         FromString(job.Name),
		IconUri:                      FromString(job.IconUri),
		CPU:                          FromInt32(job.CPU),
		Memory:                       FromInt32(job.Memory),
		EphemeralStorage:             ephemeralStorageFromAPI(job.EphemeralStorage),
		MaxNbRestart:                 FromInt32(job.MaxNbRestart),
		MaxDurationSeconds:           FromInt32(job.MaxDurationSeconds),
		AutoPreview:                  FromBool(job.AutoPreview),
		Port:                         FromInt32Pointer(prt),
		Source:                       &source,
		Schedule:                     &schedule,
		BuiltInEnvironmentVariables:  convertDomainVariablesToEnvironmentVariableList(job.BuiltInEnvironmentVariables).toTerraformList(ctx),
		EnvironmentVariables:         convertDomainVariablesToEnvironmentVariableListWithNullableInitialState(ctx, state.EnvironmentVariables, job.EnvironmentVariables, variable.ScopeJob, "VALUE").toTerraformSet(ctx),
		EnvironmentVariableAliases:   convertDomainVariablesToEnvironmentVariableListWithNullableInitialState(ctx, state.EnvironmentVariableAliases, job.EnvironmentVariables, variable.ScopeJob, "ALIAS").toTerraformSet(ctx),
		EnvironmentVariableOverrides: convertDomainVariablesToEnvironmentVariableListWithNullableInitialState(ctx, state.EnvironmentVariableOverrides, job.EnvironmentVariables, variable.ScopeJob, "OVERRIDE").toTerraformSet(ctx),
		Secrets:                      convertDomainSecretsToSecretList(state.Secrets, job.Secrets, variable.ScopeJob, "VALUE").toTerraformList(),
		SecretAliases:                convertDomainSecretsToSecretList(state.SecretAliases, job.Secrets, variable.ScopeJob, "ALIAS").toTerraformSet(ctx),
		SecretOverrides:              convertDomainSecretsToSecretList(state.SecretOverrides, job.Secrets, variable.ScopeJob, "OVERRIDE").toTerraformSet(ctx),
		EnvironmentVariableFiles:     convertDomainVariablesToEnvironmentVariableFileListWithNullableInitialState(ctx, state.EnvironmentVariableFiles, job.EnvironmentVariables, variable.ScopeJob).toTerraformSet(ctx),
		SecretFiles:                  convertDomainSecretsToSecretFileList(state.SecretFiles, job.Secrets, variable.ScopeJob).toTerraformSet(ctx),
		DeploymentStageId:            FromString(job.DeploymentStageID),
		IsSkipped:                    FromBool(job.IsSkipped),
		HealthChecks:                 &healthchecks,
		AdvancedSettingsJson:         FromString(job.AdvancedSettingsJson),
		AutoDeploy:                   FromBoolPointer(job.AutoDeploy),
		DeploymentRestrictions:       FromDeploymentRestrictionList(state.DeploymentRestrictions, job.JobDeploymentRestrictions),
		AnnotationsGroupIds:          stringSetFromAPI(state.AnnotationsGroupIds, job.AnnotationsGroupIds),
		LabelssGroupIds:              stringSetFromAPI(state.LabelssGroupIds, job.LabelsGroupIds),
		ExternalSecrets:              convertDomainExternalSecretsToExternalSecretList(job.ExternalSecrets, state.ExternalSecrets, variable.ScopeJob).toTerraformSet(ctx),
		ExternalSecretFiles:          convertDomainExternalSecretFilesToExternalSecretFileList(job.ExternalSecretFiles, state.ExternalSecretFiles, variable.ScopeJob).toTerraformSet(ctx),
		BuildSettings:                buildSettingsToState(state.BuildSettings, job.BuildSettings),
	}
}
