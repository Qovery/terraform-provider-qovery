package client

import (
	"context"
	"fmt"
	"strings"

	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/client/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain"
	"github.com/qovery/terraform-provider-qovery/internal/domain/advanced_settings"
	"github.com/qovery/terraform-provider-qovery/internal/domain/deploymentrestriction"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
)

type ApplicationResponse struct {
	ApplicationResponse                     *qovery.Application
	ApplicationDeploymentStageID            string
	ApplicationIsSkipped                    bool
	ApplicationEnvironmentVariables         []*qovery.EnvironmentVariable
	ApplicationEnvironmentVariableAliases   []*qovery.EnvironmentVariable
	ApplicationEnvironmentVariableOverrides []*qovery.EnvironmentVariable
	ApplicationSecrets                      []*qovery.Secret
	ApplicationSecretAliases                []*qovery.Secret
	ApplicationSecretOverrides              []*qovery.Secret
	ApplicationEnvironmentVariableFiles     []*qovery.EnvironmentVariable
	ApplicationSecretFiles                  []*qovery.Secret
	ApplicationCustomDomains                []*qovery.CustomDomain
	ApplicationDeploymentRestrictions       []deploymentrestriction.ServiceDeploymentRestriction
	ApplicationExternalHost                 *string
	ApplicationInternalHost                 string
	AdvancedSettingsJson                    string
	ApplicationExternalSecrets              variable.ExternalSecrets
	ApplicationExternalSecretFiles          variable.ExternalSecretFiles
}

type ApplicationCreateParams struct {
	ApplicationRequest               qovery.ApplicationRequest
	ApplicationDeploymentStageID     string
	ApplicationIsSkipped             bool
	EnvironmentVariablesDiff         EnvironmentVariablesDiff
	EnvironmentVariableAliasesDiff   EnvironmentVariablesDiff
	EnvironmentVariableOverridesDiff EnvironmentVariablesDiff
	CustomDomainsDiff                CustomDomainsDiff
	SecretsDiff                      SecretsDiff
	SecretAliasesDiff                SecretsDiff
	SecretOverridesDiff              SecretsDiff
	EnvironmentVariableFilesDiff     EnvironmentVariablesDiff
	SecretFilesDiff                  SecretsDiff
	AdvancedSettingsJson             string
	DeploymentRestrictionsDiff       deploymentrestriction.ServiceDeploymentRestrictionsDiff
	ExternalSecretsDiff              variable.ExternalSecretDiffRequest
	ExternalSecretFilesDiff          variable.ExternalSecretFileDiffRequest
}

type ApplicationUpdateParams struct {
	ApplicationEditRequest           qovery.ApplicationEditRequest
	ApplicationDeploymentStageID     string
	ApplicationIsSkipped             bool
	EnvironmentVariablesDiff         EnvironmentVariablesDiff
	EnvironmentVariableAliasesDiff   EnvironmentVariablesDiff
	EnvironmentVariableOverridesDiff EnvironmentVariablesDiff
	CustomDomainsDiff                CustomDomainsDiff
	SecretsDiff                      SecretsDiff
	SecretAliasesDiff                SecretsDiff
	SecretOverridesDiff              SecretsDiff
	EnvironmentVariableFilesDiff     EnvironmentVariablesDiff
	SecretFilesDiff                  SecretsDiff
	AdvancedSettingsJson             string
	DeploymentRestrictionsDiff       deploymentrestriction.ServiceDeploymentRestrictionsDiff
	DockerTargetBuildStage           *string
	SwitchesSource                   bool
	ExternalSecretsDiff              variable.ExternalSecretDiffRequest
	ExternalSecretFilesDiff          variable.ExternalSecretFileDiffRequest
}

func (c *Client) CreateApplication(ctx context.Context, environmentID string, params *ApplicationCreateParams) (*ApplicationResponse, *apierrors.APIError) {
	application, res, err := c.api.ApplicationsAPI.
		CreateApplication(ctx, environmentID).
		ApplicationRequest(params.ApplicationRequest).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewCreateError(apierrors.APIResourceApplication, params.ApplicationRequest.Name, res, err)
	}

	// The application now exists in Qovery, but the create is not over: the deployment
	// stage, variables, secrets and custom domains are set by separate API calls. Every
	// failure below returns partial so the resource layer can persist the application ID.
	// Returning nil leaves the application out of the Terraform state while it exists in
	// Qovery, and the next apply fails with "an application named X already exists".
	// The stage fields come from params rather than being left empty: the attach call
	// below may well have succeeded before a later one failed, in which case the
	// application really is attached to that stage in Qovery. The success path overwrites
	// them with the values the API resolved.
	partial := &ApplicationResponse{
		ApplicationResponse:          application,
		AdvancedSettingsJson:         params.AdvancedSettingsJson,
		ApplicationDeploymentStageID: params.ApplicationDeploymentStageID,
		ApplicationIsSkipped:         params.ApplicationIsSkipped,
	}

	// Attach application to deployment stage
	if len(params.ApplicationDeploymentStageID) > 0 {
		resp, err := attachServiceToDeploymentStage(ctx, c.api, params.ApplicationDeploymentStageID, application.Id, params.ApplicationIsSkipped)
		if err != nil || resp.StatusCode >= 400 {
			return partial, apierrors.NewCreateError(apierrors.APIResourceUpdateDeploymentStage, params.ApplicationDeploymentStageID, resp, err)
		}
	}

	// Get application deployment stage
	applicationDeploymentStage, resp, err := c.api.DeploymentStageMainCallsAPI.GetServiceDeploymentStage(ctx, application.Id).Execute()
	if err != nil || resp.StatusCode >= 400 {
		return partial, apierrors.NewCreateError(apierrors.APIResourceApplication, application.Id, resp, err)
	}
	partial.ApplicationDeploymentStageID = applicationDeploymentStage.Id
	partial.ApplicationIsSkipped = getServiceIsSkipped(applicationDeploymentStage, application.Id)

	applicationResponse, apiErr := c.updateApplication(
		ctx,
		application,
		params.EnvironmentVariablesDiff,
		params.EnvironmentVariableAliasesDiff,
		params.EnvironmentVariableOverridesDiff,
		params.SecretsDiff,
		params.SecretAliasesDiff,
		params.SecretOverridesDiff,
		params.EnvironmentVariableFilesDiff,
		params.SecretFilesDiff,
		params.CustomDomainsDiff,
		params.DeploymentRestrictionsDiff,
		applicationDeploymentStage.Id,
		getServiceIsSkipped(applicationDeploymentStage, application.Id),
		params.AdvancedSettingsJson,
		params.ExternalSecretsDiff,
		params.ExternalSecretFilesDiff,
	)
	if apiErr != nil {
		return partial, apiErr
	}

	return applicationResponse, nil
}

func (c *Client) GetApplication(ctx context.Context, applicationID string, advancedSettingsFromState string, isTriggeredFromImport bool) (*ApplicationResponse, *apierrors.APIError) {
	application, res, err := c.api.ApplicationMainCallsAPI.
		GetApplication(ctx, applicationID).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewReadError(apierrors.APIResourceApplication, applicationID, res, err)
	}

	environmentVariables, apiErr := c.getApplicationEnvironmentVariables(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	secrets, apiErr := c.getApplicationSecrets(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	customDomains, apiErr := c.getApplicationCustomDomains(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	hosts := c.getApplicationHosts(application, environmentVariables)

	deploymentStage, resp, err := c.api.DeploymentStageMainCallsAPI.GetServiceDeploymentStage(ctx, application.Id).Execute()
	if err != nil || resp.StatusCode >= 400 {
		return nil, apierrors.NewReadError(apierrors.APIResourceApplication, applicationID, res, err)
	}

	advancedSettingsAsJson, err := advanced_settings.NewServiceAdvancedSettingsService(c.api.GetConfig()).ReadServiceAdvancedSettings(ctx, domain.APPLICATION, applicationID, application.Environment.Id, advancedSettingsFromState, isTriggeredFromImport)
	if err != nil {
		return nil, apierrors.NewReadError(apierrors.APIResourceApplication, applicationID, nil, err)
	}

	deploymentRestrictionService, err := deploymentrestriction.NewDeploymentRestrictionService(*c.api)
	if err != nil {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, application.Id, nil, err)
	}
	deploymentRestrictions, apiErr := deploymentRestrictionService.GetServiceDeploymentRestrictions(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	externalSecrets, externalSecretFiles, apiErr := c.getApplicationExternalSecretsAndFiles(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	variables := computeAliasOverrideValueVariablesAndSecrets(environmentVariables, secrets)

	return &ApplicationResponse{
		ApplicationResponse:                     application,
		ApplicationDeploymentStageID:            deploymentStage.Id,
		ApplicationIsSkipped:                    getServiceIsSkipped(deploymentStage, application.Id),
		ApplicationEnvironmentVariables:         variables.variableValues,
		ApplicationEnvironmentVariableAliases:   variables.variableAliases,
		ApplicationEnvironmentVariableOverrides: variables.variableOverrides,
		ApplicationEnvironmentVariableFiles:     variables.variableFiles,
		ApplicationSecrets:                      variables.secretValues,
		ApplicationSecretAliases:                variables.secretAliases,
		ApplicationSecretOverrides:              variables.secretOverrides,
		ApplicationSecretFiles:                  variables.secretFiles,
		ApplicationCustomDomains:                customDomains,
		ApplicationExternalHost:                 hosts.external,
		ApplicationInternalHost:                 hosts.internal,
		AdvancedSettingsJson:                    *advancedSettingsAsJson,
		ApplicationDeploymentRestrictions:       deploymentRestrictions,
		ApplicationExternalSecrets:              externalSecrets,
		ApplicationExternalSecretFiles:          externalSecretFiles,
	}, nil
}

func (c *Client) UpdateApplication(ctx context.Context, applicationID string, params *ApplicationUpdateParams) (*ApplicationResponse, *apierrors.APIError) {
	// The edit checks the new cpu and memory against the stored limits: store raised limits first.
	err := advanced_settings.NewServiceAdvancedSettingsService(c.api.GetConfig()).RaiseResourceLimitsBeforeRequestUpdate(ctx, domain.APPLICATION, applicationID, params.AdvancedSettingsJson, params.ApplicationEditRequest.Cpu, params.ApplicationEditRequest.Memory)
	if err != nil {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, applicationID, nil, err)
	}

	application, apiErr := c.editApplication(ctx, applicationID, params.ApplicationEditRequest, params.SwitchesSource)
	if apiErr != nil {
		return nil, apiErr
	}

	// Attach service to deployment stage
	if len(params.ApplicationDeploymentStageID) > 0 {
		resp, err := attachServiceToDeploymentStage(ctx, c.api, params.ApplicationDeploymentStageID, applicationID, params.ApplicationIsSkipped)
		if err != nil || resp.StatusCode >= 400 {
			return nil, apierrors.NewUpdateError(apierrors.APIResourceUpdateDeploymentStage, applicationID, resp, err)
		}
	}

	// Get application deployment stage
	applicationDeploymentStage, resp, err := c.api.DeploymentStageMainCallsAPI.GetServiceDeploymentStage(ctx, applicationID).Execute()
	if err != nil || resp.StatusCode >= 400 {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, applicationID, resp, err)
	}

	return c.updateApplication(
		ctx,
		application,
		params.EnvironmentVariablesDiff,
		params.EnvironmentVariableAliasesDiff,
		params.EnvironmentVariableOverridesDiff,
		params.SecretsDiff,
		params.SecretAliasesDiff,
		params.SecretOverridesDiff,
		params.EnvironmentVariableFilesDiff,
		params.SecretFilesDiff,
		params.CustomDomainsDiff,
		params.DeploymentRestrictionsDiff,
		applicationDeploymentStage.Id,
		getServiceIsSkipped(applicationDeploymentStage, applicationID),
		params.AdvancedSettingsJson,
		params.ExternalSecretsDiff,
		params.ExternalSecretFilesDiff,
	)
}

// editApplication sends the edit, then sends it again when it switched the source and q-core reset
// auto_preview or auto_deploy: on a switch, q-core counts a flag equal to its stored value as left
// out, and it applies the flag on any other edit.
func (c *Client) editApplication(ctx context.Context, applicationID string, request qovery.ApplicationEditRequest, switchesSource bool) (*qovery.Application, *apierrors.APIError) {
	application, res, err := c.api.ApplicationMainCallsAPI.EditApplication(ctx, applicationID).ApplicationEditRequest(request).Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, applicationID, res, err)
	}
	if !switchesSource || !flagsResetBySwitch(request, application) {
		return application, nil
	}

	// The first edit created the new volumes and ports: send them with their ids so none is added twice.
	request.Storage = make([]qovery.ServiceStorageRequestStorageInner, 0, len(application.Storage))
	for _, s := range application.Storage {
		request.Storage = append(request.Storage, qovery.ServiceStorageRequestStorageInner{Id: &s.Id, Type: s.Type, Size: s.Size, MountPoint: s.MountPoint})
	}
	request.Ports = application.Ports
	application, res, err = c.api.ApplicationMainCallsAPI.EditApplication(ctx, applicationID).ApplicationEditRequest(request).Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, applicationID, res, err)
	}
	return application, nil
}

func flagsResetBySwitch(request qovery.ApplicationEditRequest, switched *qovery.Application) bool {
	autoPreviewReset := request.AutoPreview != nil && *request.AutoPreview != switched.GetAutoPreview()
	autoDeploy := request.AutoDeploy.Get()
	autoDeployReset := autoDeploy != nil && *autoDeploy != switched.GetAutoDeploy()
	return autoPreviewReset || autoDeployReset
}

func (c *Client) DeleteApplication(ctx context.Context, applicationID string) *apierrors.APIError {
	application, res, err := c.api.ApplicationMainCallsAPI.
		GetApplication(ctx, applicationID).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		if res.StatusCode == 404 {
			// if the application is not found, then it has already been deleted
			return nil
		}
		return apierrors.NewReadError(apierrors.APIResourceApplication, applicationID, res, err)
	}

	envChecker := newEnvironmentFinalStateCheckerWaitFunc(c, application.Environment.Id)
	if apiErr := wait(ctx, envChecker); apiErr != nil {
		return apiErr
	}

	res, err = c.api.ApplicationMainCallsAPI.
		DeleteApplication(ctx, applicationID).
		Execute()
	if err != nil || res.StatusCode >= 300 {
		return apierrors.NewDeleteError(apierrors.APIResourceApplication, applicationID, res, err)
	}

	checker := newApplicationStatusCheckerWaitFunc(c, applicationID, qovery.STATEENUM_DELETED)
	if apiErr := wait(ctx, checker); apiErr != nil {
		return apiErr
	}
	return nil
}

func (c *Client) updateApplication(
	ctx context.Context,
	application *qovery.Application,
	environmentVariablesDiff EnvironmentVariablesDiff,
	environmentVariableAliasesDiff EnvironmentVariablesDiff,
	environmentVariableOverridesDiff EnvironmentVariablesDiff,
	secretsDiff SecretsDiff,
	secretAliasesDiff SecretsDiff,
	secretOverridesDiff SecretsDiff,
	environmentVariableFilesDiff EnvironmentVariablesDiff,
	secretFilesDiff SecretsDiff,
	customDomainsDiff CustomDomainsDiff,
	deploymentRestrictionsDiff deploymentrestriction.ServiceDeploymentRestrictionsDiff,
	deploymentStageId string,
	isSkipped bool,
	advancedSettingsJson string,
	externalSecretsDiff variable.ExternalSecretDiffRequest,
	externalSecretFilesDiff variable.ExternalSecretFileDiffRequest,
) (*ApplicationResponse, *apierrors.APIError) {
	if !environmentVariablesDiff.IsEmpty() {
		if apiErr := c.updateApplicationEnvironmentVariables(ctx, application.Id, environmentVariablesDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	if !environmentVariableAliasesDiff.IsEmpty() || !environmentVariableOverridesDiff.IsEmpty() {
		// For overrides and aliases, we need to retrieve all VALUE secret ids
		variablesByNameForAliases, variablesByNameForOverrides, apiError := c.fetchVariablesForAliasesAndOverrides(ctx, application)
		if apiError != nil {
			return nil, apiError
		}
		// update aliases
		if !environmentVariableAliasesDiff.IsEmpty() {
			if apiErr := c.updateApplicationEnvironmentVariableAliases(ctx, application.Id, environmentVariableAliasesDiff, variablesByNameForAliases); apiErr != nil {
				return nil, apiErr
			}
		}

		// update overrides
		if !environmentVariableOverridesDiff.IsEmpty() {
			if apiErr := c.updateApplicationEnvironmentVariableOverrides(ctx, application.Id, environmentVariableOverridesDiff, variablesByNameForOverrides); apiErr != nil {
				return nil, apiErr
			}
		}
	}

	if !secretsDiff.IsEmpty() {
		if apiErr := c.updateApplicationSecrets(ctx, application.Id, secretsDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	if !secretAliasesDiff.IsEmpty() || !secretOverridesDiff.IsEmpty() {
		// For overrides and aliases, we need to retrieve all VALUE secret ids
		secretsByNameForAliases, secretsByNameForOverrides, apiError := c.fetchSecretsForAliasesAndOverrides(ctx, application)
		if apiError != nil {
			return nil, apiError
		}
		// update aliases
		if !secretAliasesDiff.IsEmpty() {
			if apiErr := c.updateApplicationSecretAliases(ctx, application.Id, secretAliasesDiff, secretsByNameForAliases); apiErr != nil {
				return nil, apiErr
			}
		}

		// update overrides
		if !secretOverridesDiff.IsEmpty() {
			if apiErr := c.updateApplicationSecretOverrides(ctx, application.Id, secretOverridesDiff, secretsByNameForOverrides); apiErr != nil {
				return nil, apiErr
			}
		}
	}

	if !environmentVariableFilesDiff.IsEmpty() {
		if apiErr := c.updateApplicationEnvironmentVariables(ctx, application.Id, environmentVariableFilesDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	if !secretFilesDiff.IsEmpty() {
		if apiErr := c.updateApplicationSecrets(ctx, application.Id, secretFilesDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	if !customDomainsDiff.IsEmpty() {
		if apiErr := c.updateApplicationCustomDomains(ctx, application.Id, customDomainsDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	if !externalSecretsDiff.IsEmpty() {
		if apiErr := c.updateApplicationExternalSecrets(ctx, application.Id, externalSecretsDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	if !externalSecretFilesDiff.IsEmpty() {
		if apiErr := c.updateApplicationExternalSecretFiles(ctx, application.Id, externalSecretFilesDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	deploymentRestrictionService, err := deploymentrestriction.NewDeploymentRestrictionService(*c.api)
	if err != nil {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, application.Id, nil, err)
	}
	if deploymentRestrictionsDiff.IsNotEmpty() {
		if apiErr := deploymentRestrictionService.UpdateServiceDeploymentRestrictions(ctx, application.Id, deploymentRestrictionsDiff); apiErr != nil {
			return nil, apiErr
		}
	}

	err = advanced_settings.NewServiceAdvancedSettingsService(c.api.GetConfig()).UpdateServiceAdvancedSettings(ctx, domain.APPLICATION, application.Id, advancedSettingsJson)
	if err != nil {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceApplication, application.Id, nil, err)
	}

	environmentVariables, apiErr := c.getApplicationEnvironmentVariables(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	secrets, apiErr := c.getApplicationSecrets(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	customDomains, apiErr := c.getApplicationCustomDomains(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	hosts := c.getApplicationHosts(application, environmentVariables)

	deploymentRestrictions, apiErr := deploymentRestrictionService.GetServiceDeploymentRestrictions(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	externalSecrets, externalSecretFiles, apiErr := c.getApplicationExternalSecretsAndFiles(ctx, application.Id)
	if apiErr != nil {
		return nil, apiErr
	}

	variables := computeAliasOverrideValueVariablesAndSecrets(environmentVariables, secrets)
	return &ApplicationResponse{
		ApplicationResponse:                     application,
		ApplicationEnvironmentVariables:         variables.variableValues,
		ApplicationEnvironmentVariableAliases:   variables.variableAliases,
		ApplicationEnvironmentVariableOverrides: variables.variableOverrides,
		ApplicationEnvironmentVariableFiles:     variables.variableFiles,
		ApplicationSecrets:                      variables.secretValues,
		ApplicationSecretAliases:                variables.secretAliases,
		ApplicationSecretOverrides:              variables.secretOverrides,
		ApplicationSecretFiles:                  variables.secretFiles,
		ApplicationCustomDomains:                customDomains,
		ApplicationExternalHost:                 hosts.external,
		ApplicationInternalHost:                 hosts.internal,
		ApplicationDeploymentStageID:            deploymentStageId,
		ApplicationIsSkipped:                    isSkipped,
		AdvancedSettingsJson:                    advancedSettingsJson,
		ApplicationDeploymentRestrictions:       deploymentRestrictions,
		ApplicationExternalSecrets:              externalSecrets,
		ApplicationExternalSecretFiles:          externalSecretFiles,
	}, nil
}

type applicationHosts struct {
	internal string
	external *string
}

func (c *Client) getApplicationHosts(application *qovery.Application, environmentVariables []*qovery.EnvironmentVariable) *applicationHosts {
	// Get all environment variables associated to this application,
	// and pick only the elements that I need to construct my struct below
	// Context: since I need to get the internal host of my application and this information is only available via the environment env vars,
	// then we list all env vars from the environment where the application is to take it.
	// FIXME - it's a really bad idea of doing that but I have no choice... If we change the way we structure environment variable backend side, then we will be f***ed up :/
	hostExternalKey := fmt.Sprintf("QOVERY_APPLICATION_Z%s_HOST_EXTERNAL", strings.ToUpper(strings.Split(application.Id, "-")[0]))
	hostInternalKey := fmt.Sprintf("QOVERY_APPLICATION_Z%s_HOST_INTERNAL", strings.ToUpper(strings.Split(application.Id, "-")[0]))
	// Expected host external key syntax is `QOVERY_APPLICATION_Z{APP-ID}_HOST_EXTERNAL`
	// Expected host internal key syntax is `QOVERY_APPLICATION_Z{APP-ID}_HOST_INTERNAL`

	hostExternal := ""
	hostInternal := ""
	for _, env := range environmentVariables {
		if env.Key == hostExternalKey && env.Value != nil {
			hostExternal = *env.Value
			continue
		}
		if env.Key == hostInternalKey && env.Value != nil {
			hostInternal = *env.Value
			continue
		}
		if hostInternal != "" && hostExternal != "" {
			break
		}
	}

	hosts := &applicationHosts{
		internal: hostInternal,
	}
	if hostExternal != "" {
		hosts.external = &hostExternal
	}

	return hosts
}

// fetchVariablesForAliasesAndOverrides
// returns 2 hashmaps used to send requests for variable aliases & overrides
func (c *Client) fetchVariablesForAliasesAndOverrides(ctx context.Context, app *qovery.Application) (map[string]qovery.EnvironmentVariable, map[string]qovery.EnvironmentVariable, *apierrors.APIError) {
	applicationVariables, response, err := c.api.ApplicationEnvironmentVariableAPI.ListApplicationEnvironmentVariable(ctx, app.Id).Execute()
	if err != nil || response.StatusCode >= 400 {
		return nil, nil, apierrors.NewReadError(apierrors.APIResourceApplicationEnvironmentVariable, app.Id, response, err)
	}

	variablesByNameForAliases := make(map[string]qovery.EnvironmentVariable)
	variablesByNameForOverrides := make(map[string]qovery.EnvironmentVariable)
	for _, result := range applicationVariables.Results {
		if result.VariableType == qovery.APIVARIABLETYPEENUM_VALUE || result.VariableType == qovery.APIVARIABLETYPEENUM_BUILT_IN {
			variablesByNameForAliases[result.Key] = result
		}
		if result.VariableType == qovery.APIVARIABLETYPEENUM_VALUE && (result.Scope == qovery.APIVARIABLESCOPEENUM_ENVIRONMENT || result.Scope == qovery.APIVARIABLESCOPEENUM_PROJECT) {
			variablesByNameForOverrides[result.Key] = result
		}
	}

	return variablesByNameForAliases, variablesByNameForOverrides, nil
}

// fetchSecretsForAliasesAndOverrides
// returns 2 hashmaps used to send requests for secret aliases & overrides
func (c *Client) fetchSecretsForAliasesAndOverrides(ctx context.Context, app *qovery.Application) (map[string]qovery.Secret, map[string]qovery.Secret, *apierrors.APIError) {
	applicationVariables, response, err := c.api.ApplicationSecretAPI.ListApplicationSecrets(ctx, app.Id).Execute()
	if err != nil || response.StatusCode >= 400 {
		return nil, nil, apierrors.NewReadError(apierrors.APIResourceApplicationSecret, app.Id, response, err)
	}

	secretsByNameForAliases := make(map[string]qovery.Secret)
	secretsByNameForOverrides := make(map[string]qovery.Secret)
	for _, result := range applicationVariables.Results {
		if *result.VariableType == qovery.APIVARIABLETYPEENUM_VALUE || *result.VariableType == qovery.APIVARIABLETYPEENUM_BUILT_IN {
			secretsByNameForAliases[result.Key] = result
		}
		if *result.VariableType == qovery.APIVARIABLETYPEENUM_VALUE && (result.Scope == qovery.APIVARIABLESCOPEENUM_ENVIRONMENT || result.Scope == qovery.APIVARIABLESCOPEENUM_PROJECT) {
			secretsByNameForOverrides[result.Key] = result
		}
	}

	return secretsByNameForAliases, secretsByNameForOverrides, nil
}

type ValueAliasOverrideApplicationVariable struct {
	variableValues    []*qovery.EnvironmentVariable
	variableAliases   []*qovery.EnvironmentVariable
	variableOverrides []*qovery.EnvironmentVariable
	variableFiles     []*qovery.EnvironmentVariable
	secretValues      []*qovery.Secret
	secretAliases     []*qovery.Secret
	secretOverrides   []*qovery.Secret
	secretFiles       []*qovery.Secret
}

func computeAliasOverrideValueVariablesAndSecrets(
	environmentVariables []*qovery.EnvironmentVariable,
	secrets []*qovery.Secret,
) ValueAliasOverrideApplicationVariable {
	// We need to create 4 different lists from all variables to satisfy terraform attributes: VALUE / ALIAS / OVERRIDE / FILE
	var variableValues []*qovery.EnvironmentVariable
	var variableAliases []*qovery.EnvironmentVariable
	var variableOverrides []*qovery.EnvironmentVariable
	var variableFiles []*qovery.EnvironmentVariable

	for _, variable := range environmentVariables {
		if variable.VariableType == qovery.APIVARIABLETYPEENUM_VALUE || variable.VariableType == qovery.APIVARIABLETYPEENUM_BUILT_IN {
			variableValues = append(variableValues, variable)
		}
		if variable.VariableType == qovery.APIVARIABLETYPEENUM_ALIAS {
			variableAliases = append(variableAliases, variable)
		}
		if variable.VariableType == qovery.APIVARIABLETYPEENUM_OVERRIDE {
			variableOverrides = append(variableOverrides, variable)
		}
		if variable.VariableType == qovery.APIVARIABLETYPEENUM_FILE {
			variableFiles = append(variableFiles, variable)
		}
	}

	// We need to create 4 different lists from all secrets to satisfy terraform attributes: VALUE / ALIAS / OVERRIDE / FILE
	var secretValues []*qovery.Secret
	var secretAliases []*qovery.Secret
	var secretOverrides []*qovery.Secret
	var secretFiles []*qovery.Secret

	for _, secret := range secrets {
		if *secret.VariableType == qovery.APIVARIABLETYPEENUM_VALUE || *secret.VariableType == qovery.APIVARIABLETYPEENUM_BUILT_IN {
			secretValues = append(secretValues, secret)
		}
		if *secret.VariableType == qovery.APIVARIABLETYPEENUM_ALIAS {
			secretAliases = append(secretAliases, secret)
		}
		if *secret.VariableType == qovery.APIVARIABLETYPEENUM_OVERRIDE {
			secretOverrides = append(secretOverrides, secret)
		}
		if *secret.VariableType == qovery.APIVARIABLETYPEENUM_FILE {
			secretFiles = append(secretFiles, secret)
		}
	}

	return ValueAliasOverrideApplicationVariable{
		variableValues:    variableValues,
		variableAliases:   variableAliases,
		variableOverrides: variableOverrides,
		variableFiles:     variableFiles,
		secretValues:      secretValues,
		secretAliases:     secretAliases,
		secretOverrides:   secretOverrides,
		secretFiles:       secretFiles,
	}
}
