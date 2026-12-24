package repositories

import (
	"fmt"
	"net/http"

	"github.com/qovery/terraform-provider-qovery/internal/domain/annotations_group"
	"github.com/qovery/terraform-provider-qovery/internal/domain/apitoken"
	"github.com/qovery/terraform-provider-qovery/internal/domain/argoCdCredentials"
	"github.com/qovery/terraform-provider-qovery/internal/domain/argoCdDestinationClusterMapping"
	"github.com/qovery/terraform-provider-qovery/internal/domain/labels_group"

	"github.com/qovery/terraform-provider-qovery/internal/domain/helm"
	"github.com/qovery/terraform-provider-qovery/internal/domain/helmRepository"

	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/job"

	"github.com/pkg/errors"

	"github.com/qovery/terraform-provider-qovery/internal/domain/blueprint"
	"github.com/qovery/terraform-provider-qovery/internal/domain/container"
	"github.com/qovery/terraform-provider-qovery/internal/domain/credentials"
	"github.com/qovery/terraform-provider-qovery/internal/domain/customrole"
	"github.com/qovery/terraform-provider-qovery/internal/domain/deployment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/deploymentstage"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
	"github.com/qovery/terraform-provider-qovery/internal/domain/newdeployment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/organization"
	"github.com/qovery/terraform-provider-qovery/internal/domain/project"
	"github.com/qovery/terraform-provider-qovery/internal/domain/registry"
	"github.com/qovery/terraform-provider-qovery/internal/domain/secret"
	"github.com/qovery/terraform-provider-qovery/internal/domain/terraformservice"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
	"github.com/qovery/terraform-provider-qovery/internal/infrastructure/repositories/qoveryapi"
)

var (
	ErrFailedToInitializeQoveryAPI      = errors.New("failed to initialize qovery api")
	ErrMissingRepositoriesConfiguration = errors.New("missing repositories configuration")
)

type Configuration func(repos *Repositories) error

type Repositories struct {
	CredentialsAws                  credentials.AwsRepository
	CredentialsScaleway             credentials.ScalewayRepository
	CredentialsGcp                  credentials.GcpRepository
	CredentialsAzure                credentials.AzureRepository
	CredentialsEksAnywhereVsphere   credentials.EksAnywhereVsphereRepository
	Organization                    organization.Repository
	Project                         project.Repository
	ProjectEnvironmentVariable      variable.Repository
	ProjectSecret                   secret.Repository
	Container                       container.Repository
	ContainerDeployment             deployment.Repository
	ContainerEnvironmentVariable    variable.Repository
	ContainerSecret                 secret.Repository
	ContainerRegistry               registry.Repository
	Job                             job.Repository
	JobDeployment                   deployment.Repository
	JobEnvironmentVariable          variable.Repository
	JobSecret                       secret.Repository
	Environment                     environment.Repository
	AllowedTrafficSources           environment.AllowedTrafficSourcesRepository
	EnvironmentDeployment           deployment.Repository
	EnvironmentEnvironmentVariable  variable.Repository
	EnvironmentSecret               secret.Repository
	DeploymentStage                 deploymentstage.Repository
	DeploymentEnvironment           newdeployment.EnvironmentRepository
	DeploymentStatus                newdeployment.DeploymentStatusRepository
	QoveryClient                    *qovery.APIClient
	Helm                            helm.Repository
	HelmDeployment                  deployment.Repository
	HelmEnvironmentVariable         variable.Repository
	HelmSecret                      secret.Repository
	HelmRepository                  helmRepository.Repository
	AnnotationsGroupRepository      annotations_group.Repository
	LabelsGroupRepository           labels_group.Repository
	TerraformService                terraformservice.Repository
	ArgoCdCredentials               argoCdCredentials.Repository
	ArgoCdDestinationClusterMapping argoCdDestinationClusterMapping.Repository
	ApiToken                        apitoken.Repository
	CustomRole                      customrole.Repository
	Blueprint                       blueprint.Repository
	OrganizationMember              member.Repository

	ApplicationExternalSecret      variable.ExternalSecretRepository
	ContainerExternalSecret        variable.ExternalSecretRepository
	JobExternalSecret              variable.ExternalSecretRepository
	HelmExternalSecret             variable.ExternalSecretRepository
	TerraformServiceExternalSecret variable.ExternalSecretRepository
	EnvironmentExternalSecret      variable.ExternalSecretRepository

	ApplicationExternalSecretFile      variable.ExternalSecretFileRepository
	ContainerExternalSecretFile        variable.ExternalSecretFileRepository
	JobExternalSecretFile              variable.ExternalSecretFileRepository
	HelmExternalSecretFile             variable.ExternalSecretFileRepository
	TerraformServiceExternalSecretFile variable.ExternalSecretFileRepository
	EnvironmentExternalSecretFile      variable.ExternalSecretFileRepository
}

func New(configs ...Configuration) (*Repositories, error) {
	if len(configs) == 0 {
		return nil, ErrMissingRepositoriesConfiguration
	}

	repos := &Repositories{}

	// Apply all the configs to the qoveryAPI instance.
	for _, config := range configs {
		if err := config(repos); err != nil {
			return nil, err
		}
	}

	return repos, nil
}

func WithQoveryAPI(apiToken string, providerVersion string, host string, httpClient *http.Client) Configuration {
	return func(repos *Repositories) error {
		qoveryAPI, err := qoveryapi.New(
			qoveryapi.WithHTTPClient(httpClient),
			qoveryapi.WithQoveryAPIToken(apiToken),
			qoveryapi.WithUserAgent(fmt.Sprintf("Terraform provider %s", providerVersion)),
			qoveryapi.WithServerHost(host),
		)
		if err != nil {
			return errors.Wrap(err, ErrFailedToInitializeQoveryAPI.Error())
		}

		repos.CredentialsAws = qoveryAPI.CredentialsAws
		repos.CredentialsScaleway = qoveryAPI.CredentialsScaleway
		repos.CredentialsGcp = qoveryAPI.CredentialsGcp
		repos.CredentialsAzure = qoveryAPI.CredentialsAzure
		repos.CredentialsEksAnywhereVsphere = qoveryAPI.CredentialsEksAnywhereVsphere
		repos.Organization = qoveryAPI.Organization
		repos.Project = qoveryAPI.Project
		repos.ProjectEnvironmentVariable = qoveryAPI.ProjectEnvironmentVariable
		repos.ProjectSecret = qoveryAPI.ProjectSecret
		repos.Container = qoveryAPI.Container
		repos.Job = qoveryAPI.Job
		repos.JobDeployment = qoveryAPI.JobDeployment
		repos.JobSecret = qoveryAPI.JobSecret
		repos.JobEnvironmentVariable = qoveryAPI.JobEnvironmentVariable
		repos.ContainerDeployment = qoveryAPI.ContainerDeployment
		repos.ContainerEnvironmentVariable = qoveryAPI.ContainerEnvironmentVariable
		repos.ContainerSecret = qoveryAPI.ContainerSecret
		repos.ContainerRegistry = qoveryAPI.ContainerRegistry
		repos.Environment = qoveryAPI.Environment
		repos.AllowedTrafficSources = qoveryAPI.AllowedTrafficSources
		repos.EnvironmentDeployment = qoveryAPI.EnvironmentDeployment
		repos.EnvironmentEnvironmentVariable = qoveryAPI.EnvironmentEnvironmentVariable
		repos.EnvironmentSecret = qoveryAPI.EnvironmentSecret
		repos.DeploymentStage = qoveryAPI.DeploymentStage
		repos.DeploymentEnvironment = qoveryAPI.DeploymentEnvironment
		repos.DeploymentStatus = qoveryAPI.DeploymentStatus
		repos.QoveryClient = qoveryAPI.Client
		repos.Helm = qoveryAPI.Helm
		repos.HelmDeployment = qoveryAPI.HelmDeployment
		repos.HelmSecret = qoveryAPI.HelmSecret
		repos.HelmEnvironmentVariable = qoveryAPI.HelmEnvironmentVariable
		repos.HelmRepository = qoveryAPI.HelmRepository
		repos.AnnotationsGroupRepository = qoveryAPI.AnnotationsGroup
		repos.LabelsGroupRepository = qoveryAPI.LabelsGroup
		repos.TerraformService = qoveryAPI.TerraformService
		repos.ArgoCdCredentials = qoveryAPI.ArgoCdCredentials
		repos.ArgoCdDestinationClusterMapping = qoveryAPI.ArgoCdDestinationClusterMapping
		repos.ApiToken = qoveryAPI.ApiToken
		repos.CustomRole = qoveryAPI.CustomRole
		repos.Blueprint = qoveryAPI.Blueprint
		repos.OrganizationMember = qoveryAPI.OrganizationMember

		repos.ApplicationExternalSecret = qoveryAPI.ApplicationExternalSecret
		repos.ContainerExternalSecret = qoveryAPI.ContainerExternalSecret
		repos.JobExternalSecret = qoveryAPI.JobExternalSecret
		repos.HelmExternalSecret = qoveryAPI.HelmExternalSecret
		repos.TerraformServiceExternalSecret = qoveryAPI.TerraformServiceExternalSecret
		repos.EnvironmentExternalSecret = qoveryAPI.EnvironmentExternalSecret

		repos.ApplicationExternalSecretFile = qoveryAPI.ApplicationExternalSecretFile
		repos.ContainerExternalSecretFile = qoveryAPI.ContainerExternalSecretFile
		repos.JobExternalSecretFile = qoveryAPI.JobExternalSecretFile
		repos.HelmExternalSecretFile = qoveryAPI.HelmExternalSecretFile
		repos.TerraformServiceExternalSecretFile = qoveryAPI.TerraformServiceExternalSecretFile
		repos.EnvironmentExternalSecretFile = qoveryAPI.EnvironmentExternalSecretFile

		return nil
	}
}
