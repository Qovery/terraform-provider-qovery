package qovery

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/client"
	"github.com/qovery/terraform-provider-qovery/client/httpclient"
	"github.com/qovery/terraform-provider-qovery/internal/application/services"
	"github.com/qovery/terraform-provider-qovery/internal/domain/advanced_settings"
	"github.com/qovery/terraform-provider-qovery/internal/domain/annotations_group"
	"github.com/qovery/terraform-provider-qovery/internal/domain/apitoken"
	"github.com/qovery/terraform-provider-qovery/internal/domain/argoCdCredentials"
	"github.com/qovery/terraform-provider-qovery/internal/domain/argoCdDestinationClusterMapping"
	"github.com/qovery/terraform-provider-qovery/internal/domain/blueprint"
	"github.com/qovery/terraform-provider-qovery/internal/domain/container"
	"github.com/qovery/terraform-provider-qovery/internal/domain/credentials"
	"github.com/qovery/terraform-provider-qovery/internal/domain/customrole"
	"github.com/qovery/terraform-provider-qovery/internal/domain/deploymentstage"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/gittoken"
	"github.com/qovery/terraform-provider-qovery/internal/domain/helm"
	"github.com/qovery/terraform-provider-qovery/internal/domain/helmRepository"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
	"github.com/qovery/terraform-provider-qovery/internal/domain/labels_group"
	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
	"github.com/qovery/terraform-provider-qovery/internal/domain/newdeployment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/organization"
	"github.com/qovery/terraform-provider-qovery/internal/domain/project"
	"github.com/qovery/terraform-provider-qovery/internal/domain/registry"
	"github.com/qovery/terraform-provider-qovery/internal/domain/terraformservice"
)

const APITokenEnvName = "QOVERY_API_TOKEN"

// Ensure provider defined types fully satisfy terraform framework interfaces.
var _ provider.Provider = &qProvider{}

// qProvider satisfies the provider.Provider interface and usually is included
// with all Resource and DataSource implementations.
type qProvider struct {
	// configured is set to true at the end of the Configure method.
	// This can be used in organizationResource and DataSource implementations to verify
	// that the provider was previously configured.
	configured bool

	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string

	// client is set at the end of the Configure method.
	// This is used to make http request to Qovery API.
	client *client.Client

	// organizationService is an instance of an organization.Service that handles the domain logic.
	organizationService organization.Service

	// awsCredentialsService is an instance of a credentials.AwsService that handles the domain logic.
	awsCredentialsService credentials.AwsService

	// scalewayCredentialsService is an instance of a credentials.ScalewayService that handles the domain logic.
	scalewayCredentialsService credentials.ScalewayService

	// gcpCredentialsService is an instance of a credentials.GcpService that handles the domain logic.
	gcpCredentialsService credentials.GcpService

	// azureCredentialsService is an instance of a credentials.AzureService that handles the domain logic.
	azureCredentialsService credentials.AzureService

	// eksAnywhereVsphereCredentialsService is an instance of a credentials.EksAnywhereVsphereService that handles the domain logic.
	eksAnywhereVsphereCredentialsService credentials.EksAnywhereVsphereService

	// projectService is an instance of a project.Service that handles the domain logic.
	projectService project.Service

	// containerService is an instance of a container.Service that handles the domain logic.
	containerService container.Service

	// jobService is an instance of a job.Service that handles the domain logic.
	jobService job.Service

	// containerRegistryService is an instance of a registry.Service that handles the domain logic.
	containerRegistryService registry.Service

	// environmentService is an instance of an environment.Service that handles the domain logic.
	environmentService environment.Service

	// environmentIsolationOpenPortsService is an instance of an environment.IsolationOpenPortsService that handles the domain logic.
	environmentIsolationOpenPortsService environment.IsolationOpenPortsService

	// environmentNetworkIsolationStatusService is an instance of an environment.NetworkIsolationStatusService that handles the domain logic.
	environmentNetworkIsolationStatusService environment.NetworkIsolationStatusService

	// environmentAllowedTrafficSourcesService is an instance of an environment.AllowedTrafficSourcesService that handles the domain logic.
	environmentAllowedTrafficSourcesService environment.AllowedTrafficSourcesService

	// deploymentStageService is an instance of an deploymentstage.Service that handles the domain logic.
	deploymentStageService deploymentstage.Service

	// deploymentService is an instance of a newdeployment.Service that handles the domain logic.
	deploymentService newdeployment.Service

	gitTokenService gittoken.Service

	// helmService is an instance of a helm.Service that handles the domain logic.
	helmService helm.Service

	// helmRegistryService is an instance of a registry.Service that handles the domain logic.
	helmRepositoryService helmRepository.Service

	// annotationsGroupService is an instance of an annotations_group.Service that handles the domain logic.
	annotationsGroupService annotations_group.Service

	// labelsGroupService is an instance of a labels_group.Service that handles the domain logic.
	labelsGroupService labels_group.Service

	// terraformServiceService is an instance of a terraformservice.Service that handles the domain logic.
	terraformServiceService terraformservice.Service

	// advancedSettingsService validates advanced_settings_json keys at plan time.
	// It holds a per-service-type cache, so it is constructed once and shared across resources.
	advancedSettingsService *advanced_settings.ServiceAdvancedSettingsService

	// clusterAdvancedSettingsService validates cluster advanced_settings_json keys at plan time.
	// It caches the default cluster key set, so it is constructed once and shared.
	clusterAdvancedSettingsService *advanced_settings.ClusterAdvancedSettingsService

	// argoCdCredentialsService is an instance of an argoCdCredentials.Service that handles the domain logic.
	argoCdCredentialsService argoCdCredentials.Service

	// argoCdDestinationClusterMappingService is an instance of an argoCdDestinationClusterMapping.Service that handles the domain logic.
	argoCdDestinationClusterMappingService argoCdDestinationClusterMapping.Service

	// apiTokenService is an instance of an apitoken.Service that handles the domain logic.
	apiTokenService apitoken.Service

	// customRoleService is an instance of a customrole.Service that handles the domain logic.
	customRoleService customrole.Service

	// blueprintService is an instance of a blueprint.Service that handles the domain logic.
	blueprintService blueprint.Service

	// organizationMemberService is an instance of a member.Service that handles the domain logic.
	organizationMemberService member.Service
}

// providerData can be used to store data from the Terraform configuration.
type providerData struct {
	Token types.String `tfsdk:"token"`
}

func (p *qProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "qovery"
	resp.Version = p.version
}

func (p *qProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	// Retrieve provider data from configuration
	var data providerData
	diags := req.Config.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	// User must provide a token to the provider
	if data.Token.IsUnknown() {
		// Cannot connect to client with an unknown value
		resp.Diagnostics.AddWarning(
			"Unable to create client",
			"Cannot use unknown value as token",
		)
		return
	}

	token := data.Token.ValueString()
	if data.Token.IsNull() {
		token = os.Getenv(APITokenEnvName)
	}

	if token == "" {
		// Error vs warning - empty value must stop execution
		resp.Diagnostics.AddError(
			"Unable to find token",
			"Token cannot be an empty string",
		)
		return
	}

	// hack for tests
	testQoveryHost, isQoveryHostPresent := os.LookupEnv("TEST_QOVERY_HOST")
	host := ""
	if isQoveryHostPresent {
		host = testQoveryHost
	} else {
		host = "https://api.qovery.com"
	}

	// One HTTP client carries every Qovery API call, so all of them get the same retry policy.
	httpClient := httpclient.New()

	// Initialize qovery client
	domainServices, err := services.New(services.WithQoveryRepository(token, p.version, host, httpClient))
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to initialize domain services",
			err.Error(),
		)
		return
	}

	// Create a new Qovery client and set it to the provider client
	p.configured = true
	p.client = client.New(token, p.version, host, httpClient)
	p.advancedSettingsService = advanced_settings.NewServiceAdvancedSettingsService(p.client.GetConfig())
	p.clusterAdvancedSettingsService = advanced_settings.NewClusterAdvancedSettingsService(p.client.GetConfig())
	p.organizationService = domainServices.Organization
	p.awsCredentialsService = domainServices.CredentialsAws
	p.scalewayCredentialsService = domainServices.CredentialsScaleway
	p.gcpCredentialsService = domainServices.CredentialsGcp
	p.azureCredentialsService = domainServices.CredentialsAzure
	p.eksAnywhereVsphereCredentialsService = domainServices.CredentialsEksAnywhereVsphere
	p.projectService = domainServices.Project
	p.containerService = domainServices.Container
	p.jobService = domainServices.Job
	p.containerRegistryService = domainServices.ContainerRegistry
	p.environmentService = domainServices.Environment
	p.environmentIsolationOpenPortsService = domainServices.EnvironmentIsolationOpenPorts
	p.environmentNetworkIsolationStatusService = domainServices.EnvironmentIsolationStatus
	p.environmentAllowedTrafficSourcesService = domainServices.AllowedTrafficSources
	p.deploymentStageService = domainServices.DeploymentStage
	p.deploymentService = domainServices.Deployment
	p.gitTokenService = domainServices.GitToken
	p.helmService = domainServices.Helm
	p.helmRepositoryService = domainServices.HelmRepository
	p.annotationsGroupService = domainServices.AnnotationsGroup
	p.labelsGroupService = domainServices.LabelsGroup
	p.terraformServiceService = domainServices.TerraformService
	p.argoCdCredentialsService = domainServices.ArgoCdCredentials
	p.argoCdDestinationClusterMappingService = domainServices.ArgoCdDestinationClusterMapping
	p.apiTokenService = domainServices.ApiToken
	p.customRoleService = domainServices.CustomRole
	p.blueprintService = domainServices.Blueprint
	p.organizationMemberService = domainServices.OrganizationMember

	resp.DataSourceData = p
	resp.ResourceData = p
}

func (p *qProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newApplicationResource,
		newAwsCredentialsResource,
		newClusterResource,
		newClusterDNSProviderResource,
		newDatabaseResource,
		newEnvironmentResource,
		newEnvironmentIsolationOpenPortsResource,
		newEnvironmentIsolationAllowedTrafficSourcesResource,
		newOrganizationResource,
		newProjectResource,
		newScalewayCredentialsResource,
		newGcpCredentialsResource,
		newContainerResource,
		newContainerRegistryResource,
		newJobResource,
		newDeploymentStageResource,
		newDeploymentResource,
		newGitTokenResource,
		newHelmResource,
		newHelmRepositoryResource,
		newAnnotationsGroupResource,
		newLabelsGroupResource,
		newTerraformServiceResource,
		newEksAnywhereVsphereCredentialsResource,
		newArgoCdCredentialsResource,
		newArgoCdDestinationClusterMappingResource,
		newApiTokenResource,
		newCustomRoleResource,
		newBlueprintResource,
		newOrganizationMemberResource,
	}
}

func (p *qProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newApplicationDataSource,
		newAwsCredentialsDataSource,
		newClusterDataSource,
		newContainerDataSource,
		newContainerRegistryDataSource,
		newJobDataSource,
		newDatabaseDataSource,
		newEnvironmentDataSource,
		newEnvironmentNetworkIsolationStatusDataSource,
		newOrganizationDataSource,
		newTerraformServiceDataSource,
		newProjectDataSource,
		newScalewayCredentialsDataSource,
		newGcpCredentialsDataSource,
		newAzureCredentialsDataSource,
		newDeploymentStageDataSource,
		newDeploymentDataSource,
		newGitTokenDataSource,
		newHelmDataSource,
		newhelmRepositoryDataSource,
		newAnnotationsGroupDataSource,
		newLabelsGroupDataSource,
		newEksAnywhereVsphereCredentialsDataSource,
		newApiTokenDataSource,
		newCustomRoleDataSource,
		newBlueprintDataSource,
		newOrganizationMemberDataSource,
	}
}

func (p *qProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The [Qovery](https://www.qovery.com/) provider manages Qovery resources through the Qovery API.",
		Attributes: map[string]schema.Attribute{
			"token": schema.StringAttribute{
				MarkdownDescription: "Qovery API token, read from the `" + APITokenEnvName + "` environment variable when omitted. " +
					"Create one in the [Qovery Console](https://console.qovery.com), under Settings > API Tokens.",
				Optional:  true,
				Sensitive: true,
			},
		},
	}
}

func (p qProvider) GetClient() *client.Client {
	return p.client
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &qProvider{
			version: version,
		}
	}
}
