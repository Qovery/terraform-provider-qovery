package qovery

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/client"
	"github.com/qovery/terraform-provider-qovery/internal/domain/container"
	"github.com/qovery/terraform-provider-qovery/internal/domain/deploymentrestriction"
	"github.com/qovery/terraform-provider-qovery/internal/domain/port"
	"github.com/qovery/terraform-provider-qovery/internal/domain/storage"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
)

type Container struct {
	ID                           types.String     `tfsdk:"id"`
	EnvironmentID                types.String     `tfsdk:"environment_id"`
	RegistryID                   types.String     `tfsdk:"registry_id"`
	Name                         types.String     `tfsdk:"name"`
	IconUri                      types.String     `tfsdk:"icon_uri"`
	ImageName                    types.String     `tfsdk:"image_name"`
	Tag                          types.String     `tfsdk:"tag"`
	Entrypoint                   types.String     `tfsdk:"entrypoint"`
	CPU                          types.Int64      `tfsdk:"cpu"`
	Memory                       types.Int64      `tfsdk:"memory"`
	EphemeralStorage             types.Int64      `tfsdk:"ephemeral_storage"`
	MinRunningInstances          types.Int64      `tfsdk:"min_running_instances"`
	MaxRunningInstances          types.Int64      `tfsdk:"max_running_instances"`
	AutoPreview                  types.Bool       `tfsdk:"auto_preview"`
	BuiltInEnvironmentVariables  types.List       `tfsdk:"built_in_environment_variables"`
	EnvironmentVariables         types.Set        `tfsdk:"environment_variables"`
	EnvironmentVariableAliases   types.Set        `tfsdk:"environment_variable_aliases"`
	EnvironmentVariableOverrides types.Set        `tfsdk:"environment_variable_overrides"`
	Secrets                      types.List       `tfsdk:"secrets"`
	SecretAliases                types.Set        `tfsdk:"secret_aliases"`
	SecretOverrides              types.Set        `tfsdk:"secret_overrides"`
	EnvironmentVariableFiles     types.Set        `tfsdk:"environment_variable_files"`
	SecretFiles                  types.Set        `tfsdk:"secret_files"`
	ExternalSecrets              types.Set        `tfsdk:"external_secrets"`
	ExternalSecretFiles          types.Set        `tfsdk:"external_secret_files"`
	Storages                     types.Set        `tfsdk:"storage"`
	Ports                        types.List       `tfsdk:"ports"`
	Arguments                    types.List       `tfsdk:"arguments"`
	CustomDomains                types.Set        `tfsdk:"custom_domains"`
	ExternalHost                 types.String     `tfsdk:"external_host"`
	InternalHost                 types.String     `tfsdk:"internal_host"`
	DeploymentStageId            types.String     `tfsdk:"deployment_stage_id"`
	IsSkipped                    types.Bool       `tfsdk:"is_skipped"`
	Healthchecks                 *HealthChecks    `tfsdk:"healthchecks"`
	AdvancedSettingsJson         types.String     `tfsdk:"advanced_settings_json"`
	AutoDeploy                   types.Bool       `tfsdk:"auto_deploy"`
	AnnotationsGroupIds          types.Set        `tfsdk:"annotations_group_ids"`
	LabelsGroupIds               types.Set        `tfsdk:"labels_group_ids"`
	Autoscaling                  types.Object     `tfsdk:"autoscaling"`
	Source                       *ContainerSource `tfsdk:"source"`
	BuildSettings                types.Object     `tfsdk:"build_settings"`
	DeploymentRestrictions       types.Set        `tfsdk:"deployment_restrictions"`
}

func (cont Container) EnvironmentVariableList() EnvironmentVariableList {
	return toEnvironmentVariableList(cont.EnvironmentVariables)
}

func (cont Container) EnvironmentVariableAliasList() EnvironmentVariableList {
	return toEnvironmentVariableList(cont.EnvironmentVariableAliases)
}

func (cont Container) EnvironmentVariableOverrideList() EnvironmentVariableList {
	return toEnvironmentVariableList(cont.EnvironmentVariableOverrides)
}

func (cont Container) BuiltInEnvironmentVariableList() EnvironmentVariableList {
	return toEnvironmentVariableListFromTerraformList(cont.BuiltInEnvironmentVariables)
}

func (cont Container) SecretList() SecretList {
	return ToSecretList(cont.Secrets)
}

func (cont Container) SecretAliasesList() SecretList {
	return ToSecretList(cont.SecretAliases)
}

func (cont Container) SecretOverridesList() SecretList {
	return ToSecretList(cont.SecretOverrides)
}

func (cont Container) EnvironmentVariableFileList() EnvironmentVariableFileList {
	return toEnvironmentVariableFileList(cont.EnvironmentVariableFiles)
}

func (cont Container) SecretFileList() SecretFileList {
	return toSecretFileList(cont.SecretFiles)
}

func (cont Container) ExternalSecretList() ExternalSecretList {
	return toExternalSecretList(cont.ExternalSecrets)
}

func (cont Container) ExternalSecretFileList() ExternalSecretFileList {
	return toExternalSecretFileList(cont.ExternalSecretFiles)
}

func (cont Container) StorageList() StorageList {
	return toStorageList(cont.Storages)
}

func (cont Container) PortList() PortList {
	return toPortList(cont.Ports)
}

func (cont Container) ArgumentList() []string {
	return ToStringArray(cont.Arguments)
}

func (cont Container) CustomDomainsList() CustomDomainList {
	return toCustomDomainList(cont.CustomDomains)
}

// toUpsertServiceRequest builds the request from the plan, state is nil on create.
// secretValuesWo holds the secrets[].value_wo read from the config.
func (cont Container) toUpsertServiceRequest(state *Container, secretValuesWo writeOnlySecretValues) (*container.UpsertServiceRequest, error) {
	var stateEnvironmentVariables EnvironmentVariableList
	var stateEnvironmentVariableAliases EnvironmentVariableList
	var stateEnvironmentVariableOverrides EnvironmentVariableList
	var stateEnvironmentVariableFiles EnvironmentVariableFileList
	var stateSecrets SecretList
	var stateSecretAliases SecretList
	var stateSecretOverrides SecretList
	var stateSecretFiles SecretFileList
	var stateCustomDomains CustomDomainList
	var stateExternalSecrets ExternalSecretList
	var stateExternalSecretFiles ExternalSecretFileList
	var stateDeploymentRestrictions types.Set

	if state != nil {
		stateEnvironmentVariables = state.EnvironmentVariableList()
		stateEnvironmentVariableAliases = state.EnvironmentVariableAliasList()
		stateEnvironmentVariableOverrides = state.EnvironmentVariableOverrideList()
		stateEnvironmentVariableFiles = state.EnvironmentVariableFileList()
		stateSecrets = state.SecretList()
		stateSecretAliases = state.SecretAliasesList()
		stateSecretOverrides = state.SecretOverridesList()
		stateSecretFiles = state.SecretFileList()
		stateCustomDomains = state.CustomDomainsList()
		stateExternalSecrets = state.ExternalSecretList()
		stateExternalSecretFiles = state.ExternalSecretFileList()
		stateDeploymentRestrictions = state.DeploymentRestrictions
	}

	deploymentRestrictionsDiff, err := deploymentrestriction.ToDeploymentRestrictionDiff(cont.DeploymentRestrictions, &stateDeploymentRestrictions)
	if err != nil {
		return nil, err
	}

	return &container.UpsertServiceRequest{
		ContainerUpsertRequest:       cont.toUpsertRepositoryRequest(cont.CustomDomainsList().diff(stateCustomDomains), state),
		EnvironmentVariables:         cont.EnvironmentVariableList().diffRequest(stateEnvironmentVariables),
		EnvironmentVariableAliases:   cont.EnvironmentVariableAliasList().diffRequest(stateEnvironmentVariableAliases),
		EnvironmentVariableOverrides: cont.EnvironmentVariableOverrideList().diffRequest(stateEnvironmentVariableOverrides),
		EnvironmentVariableFiles:     cont.EnvironmentVariableFileList().diffRequest(stateEnvironmentVariableFiles),
		Secrets:                      cont.SecretList().diffRequest(stateSecrets, secretValuesWo),
		SecretAliases:                cont.SecretAliasesList().diffRequest(stateSecretAliases, nil),
		SecretOverrides:              cont.SecretOverridesList().diffRequest(stateSecretOverrides, nil),
		SecretFiles:                  cont.SecretFileList().diffRequest(stateSecretFiles),
		ExternalSecrets:              cont.ExternalSecretList().diffRequest(stateExternalSecrets),
		ExternalSecretFiles:          cont.ExternalSecretFileList().diffRequest(stateExternalSecretFiles),
		DeploymentRestrictionsDiff:   *deploymentRestrictionsDiff,
	}, nil
}

// toUpsertRepositoryRequest sends either the image or the Git repository source of the plan. state is
// nil on create; a state with a Git repository source makes the image a source, to switch back to it.
// A storage without a known id in the plan takes the id of the state storage at its mount point, so
// q-core keeps that disk.
func (cont Container) toUpsertRepositoryRequest(customDomainsDiff client.CustomDomainsDiff, state *Container) container.UpsertRepositoryRequest {
	stateStorageIDsByMountPoint := make(map[string]types.String)
	if state != nil {
		for _, store := range state.StorageList() {
			stateStorageIDsByMountPoint[ToString(store.MountPoint)] = store.ID
		}
	}

	storageList := cont.StorageList()
	storages := make([]storage.UpsertRequest, 0, len(storageList))
	for _, store := range storageList {
		if stateID, ok := stateStorageIDsByMountPoint[ToString(store.MountPoint)]; ok && (store.ID.IsNull() || store.ID.IsUnknown()) {
			store.ID = stateID
		}
		storages = append(storages, store.toUpsertRequest())
	}

	portList := cont.PortList()
	ports := make([]port.UpsertRequest, 0, len(portList))
	for _, prt := range portList {
		ports = append(ports, prt.toUpsertRequest())
	}

	annotationsGroupIds := make([]string, 0, len(cont.AnnotationsGroupIds.Elements()))
	for _, id := range cont.AnnotationsGroupIds.Elements() {
		id := id.(types.String)
		annotationsGroupIds = append(annotationsGroupIds, id.ValueString())
	}

	labelsGroupIds := make([]string, 0, len(cont.LabelsGroupIds.Elements()))
	for _, id := range cont.LabelsGroupIds.Elements() {
		id := id.(types.String)
		labelsGroupIds = append(labelsGroupIds, id.ValueString())
	}

	request := container.UpsertRepositoryRequest{
		Name:                 ToString(cont.Name),
		IconUri:              ToStringPointer(cont.IconUri),
		AutoPreview:          ToBoolPointer(cont.AutoPreview),
		Entrypoint:           ToStringPointer(cont.Entrypoint),
		CPU:                  ToInt32Pointer(cont.CPU),
		Memory:               ToInt32Pointer(cont.Memory),
		EphemeralStorage:     ToInt32Pointer(cont.EphemeralStorage),
		MinRunningInstances:  ToInt32Pointer(cont.MinRunningInstances),
		MaxRunningInstances:  ToInt32Pointer(cont.MaxRunningInstances),
		Arguments:            cont.ArgumentList(),
		Storages:             storages,
		Ports:                ports,
		DeploymentStageID:    ToString(cont.DeploymentStageId),
		IsSkipped:            ToBool(cont.IsSkipped),
		Healthchecks:         cont.Healthchecks.toHealthchecksRequest(),
		AdvancedSettingsJson: ToString(cont.AdvancedSettingsJson),
		CustomDomains:        customDomainsDiff,
		AutoDeploy:           *qovery.NewNullableBool(ToBoolPointer(cont.AutoDeploy)),
		AnnotationsGroupIds:  annotationsGroupIds,
		LabelsGroupIds:       labelsGroupIds,
		Autoscaling:          toQoveryAutoscaling(cont.Autoscaling),
	}

	if gitSource := cont.Source.gitRepository().toDomain(); gitSource != nil {
		stateBuildSettings := types.ObjectNull(buildSettingsAttrTypes)
		if state != nil {
			stateBuildSettings = state.BuildSettings
		}
		request.GitSource = gitSource
		request.BuildSettings = buildSettingsRequest(cont.BuildSettings, stateBuildSettings)
		return request
	}

	request.RegistryID = ToString(cont.RegistryID)
	request.ImageName = ToString(cont.ImageName)
	request.Tag = ToString(cont.Tag)
	request.ImageAsSource = state != nil && state.Source.gitRepository() != nil
	return request
}

func convertDomainContainerToContainer(ctx context.Context, state Container, container *container.Container) Container {
	healthchecks := convertHealthchecksResponseToDomain(container.Healthchecks)
	return Container{
		ID:                           FromString(container.ID.String()),
		EnvironmentID:                FromString(container.EnvironmentID.String()),
		RegistryID:                   FromString(container.RegistryID.String()),
		Name:                         FromString(container.Name),
		IconUri:                      FromString(container.IconUri),
		ImageName:                    FromString(container.ImageName),
		Tag:                          FromString(container.Tag),
		CPU:                          FromInt32(container.CPU),
		Memory:                       FromInt32(container.Memory),
		EphemeralStorage:             ephemeralStorageFromAPI(container.EphemeralStorage),
		MinRunningInstances:          FromInt32(container.MinRunningInstances),
		MaxRunningInstances:          FromInt32(container.MaxRunningInstances),
		AutoPreview:                  FromBool(container.AutoPreview),
		Entrypoint:                   optionalStringFromAPI(state.Entrypoint, container.Entrypoint),
		Arguments:                    stringListFromAPI(state.Arguments, container.Arguments),
		Storages:                     convertDomainStoragesToStorageList(state.Storages, container.Storages).toTerraformSet(ctx),
		Ports:                        convertDomainPortsToPortList(ctx, state.Ports, container.Ports).toTerraformList(ctx),
		BuiltInEnvironmentVariables:  convertDomainVariablesToEnvironmentVariableList(container.BuiltInEnvironmentVariables).toTerraformList(ctx),
		EnvironmentVariables:         convertDomainVariablesToEnvironmentVariableListWithNullableInitialState(ctx, state.EnvironmentVariables, container.EnvironmentVariables, variable.ScopeContainer, "VALUE").toTerraformSet(ctx),
		EnvironmentVariableAliases:   convertDomainVariablesToEnvironmentVariableListWithNullableInitialState(ctx, state.EnvironmentVariableAliases, container.EnvironmentVariables, variable.ScopeContainer, "ALIAS").toTerraformSet(ctx),
		EnvironmentVariableOverrides: convertDomainVariablesToEnvironmentVariableListWithNullableInitialState(ctx, state.EnvironmentVariableOverrides, container.EnvironmentVariables, variable.ScopeContainer, "OVERRIDE").toTerraformSet(ctx),
		Secrets:                      convertDomainSecretsToSecretList(state.Secrets, container.Secrets, variable.ScopeContainer, "VALUE").toTerraformList(),
		SecretAliases:                convertDomainSecretsToSecretList(state.SecretAliases, container.Secrets, variable.ScopeContainer, "ALIAS").toTerraformSet(ctx),
		SecretOverrides:              convertDomainSecretsToSecretList(state.SecretOverrides, container.Secrets, variable.ScopeContainer, "OVERRIDE").toTerraformSet(ctx),
		EnvironmentVariableFiles:     convertDomainVariablesToEnvironmentVariableFileListWithNullableInitialState(ctx, state.EnvironmentVariableFiles, container.EnvironmentVariables, variable.ScopeContainer).toTerraformSet(ctx),
		SecretFiles:                  convertDomainSecretsToSecretFileList(state.SecretFiles, container.Secrets, variable.ScopeContainer).toTerraformSet(ctx),
		InternalHost:                 FromStringPointer(container.InternalHost),
		ExternalHost:                 FromStringPointer(container.ExternalHost),
		DeploymentStageId:            FromString(container.DeploymentStageID),
		IsSkipped:                    FromBool(container.IsSkipped),
		Healthchecks:                 &healthchecks,
		AdvancedSettingsJson:         FromString(container.AdvancedSettingsJson),
		CustomDomains:                fromCustomDomainList(state.CustomDomains, container.CustomDomains).toTerraformSet(ctx),
		AutoDeploy:                   FromBoolPointer(container.AutoDeploy),
		AnnotationsGroupIds:          stringSetFromAPI(state.AnnotationsGroupIds, container.AnnotationsGroupIds),
		LabelsGroupIds:               stringSetFromAPI(state.LabelsGroupIds, container.LabelsGroupIds),
		Autoscaling:                  fromAutoscaling(container.Autoscaling, state.Autoscaling),
		ExternalSecrets:              convertDomainExternalSecretsToExternalSecretList(container.ExternalSecrets, state.ExternalSecrets, variable.ScopeContainer).toTerraformSet(ctx),
		ExternalSecretFiles:          convertDomainExternalSecretFilesToExternalSecretFileList(container.ExternalSecretFiles, state.ExternalSecretFiles, variable.ScopeContainer).toTerraformSet(ctx),
		Source:                       containerSourceFromDomain(state.Source, container.GitSource),
		BuildSettings:                buildSettingsToState(state.BuildSettings, container.BuildSettings),
		DeploymentRestrictions:       FromDeploymentRestrictionList(state.DeploymentRestrictions, container.DeploymentRestrictions),
	}
}

// convertUpdatedContainerToContainer returns the state to store after an update from prior to plan.
func convertUpdatedContainerToContainer(ctx context.Context, plan Container, prior Container, cont *container.Container) Container {
	updated := convertDomainContainerToContainer(ctx, plan, cont)
	if prior.Source.gitRepository() == nil || plan.Source.gitRepository() == nil {
		return updated
	}

	// The API returns the running image, which changes when a build finishes after the plan:
	// keep the planned one; the next refresh records the new build.
	updated.RegistryID = knownOr(plan.RegistryID, updated.RegistryID)
	updated.ImageName = knownOr(plan.ImageName, updated.ImageName)
	updated.Tag = knownOr(plan.Tag, updated.Tag)
	return updated
}
