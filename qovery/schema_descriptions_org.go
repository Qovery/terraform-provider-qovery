package qovery

import (
	"strconv"
	"strings"

	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/blueprint"
	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
	"github.com/qovery/terraform-provider-qovery/internal/domain/registry"
	"github.com/qovery/terraform-provider-qovery/qovery/descriptions"
)

// Descriptions shared by the organization-level resources, the project and environment resources
// and their data sources: a resource and its data source read the same base sentence from here.

// storedDescriptionDescription describes the description attribute whose schema Default is
// storedDescriptionDefault, an empty string.
func storedDescriptionDescription(kind string) string {
	return descriptions.NewStringDefaultDescription(descriptionDescription(kind), strconv.Quote(storedDescriptionDefault))
}

// usedByKinds appends the kinds of container registry or helm repository that use a config key.
func usedByKinds[K ~string](description string, kinds ...K) string {
	names := make([]string, len(kinds))
	for i, kind := range kinds {
		names[i] = "`" + string(kind) + "`"
	}
	list := names[len(names)-1]
	if len(names) > 1 {
		list = strings.Join(names[:len(names)-1], ", ") + " and " + list
	}
	return description + " Used by " + list + "."
}

// Environment.
const (
	environmentProjectIDDescription = "ID of the project."
	environmentClusterIDDescription = "ID of the cluster the environment deploys to."
	environmentModeDescription      = "Mode of the environment."

	environmentOnDemandPreviewDescription = "Whether the preview environments of this environment start on request: when a pull request opens, Qovery comments the commands that start the preview instead of starting it. It has an effect only when a service of the environment has `auto_preview = true`."
	environmentOnDemandPreviewRemovalNote = " Set to `false` on creation when omitted. Removing it from the configuration keeps the current value."

	environmentIsolatedDescription = "Whether the environment asks for network isolation: Qovery blocks new incoming connections from other environments and leaves outgoing traffic untouched. It says what is asked, not what the cluster applies: see the [network isolation guide](" + networkIsolationGuideURL + ")."
	environmentIsolatedRemovalNote = " When omitted on creation, it takes the cluster's default, `network.isolation.new_environments_isolated`: managed EKS, AKS, GKE and Kapsule clusters created since the default changed start new environments isolated unless that setting is turned off. Removing it from the configuration keeps the current value: set `false` to turn isolation off."

	environmentIsolationOpenPortsDescription = "Ports of the environment's services that take new connections from outside the environment while it is isolated: each one is reachable from every pod of the cluster and from any address that can reach the pods. See the [network isolation guide](" + networkIsolationGuideURL + ")."
	environmentIsolationOpenPortServiceID    = "ID of a service of the environment."
	environmentIsolationOpenPortPort         = "Port the service's pods listen on."
	environmentIsolationOpenPortProtocol     = "Transport protocol of the port."

	environmentIsolationOpenPortsResourceDescription = "Manages the open ports of an environment as one list: declare one per environment, and destroying it clears the whole list. Qovery uses them only while the environment is isolated, and a service's public TCP and UDP ports are already open; for an agent on the cluster, add its namespace to the cluster's `network.isolation.allowed_namespaces` instead (see the [network isolation guide](" + networkIsolationGuideURL + "))."
	environmentIsolationOpenPortsIDDescription       = "ID of the environment, the same as `environment_id`."

	environmentIsolationAllowedTrafficSourcesResourceDescription = "Manages the environments and projects an isolated environment still accepts new connections from, as one list: declare one per environment, and destroying it clears the whole list. Qovery applies the list at the environment's next successful deploy or restart, and uses it only while the environment is isolated (see the [network isolation guide](" + networkIsolationGuideURL + "))."
	environmentIsolationAllowedTrafficSourcesIDDescription       = "ID of the environment, the same as `environment_id`."
	environmentIsolationAllowedTrafficSourcesDescription         = "Sources whose pods may open connections to the environment while it is isolated, 0 to 50 entries: `[]` keeps the list empty. An environment source must be on the same cluster; a project source stands for the project's environments on this cluster, preview environments excluded."
	environmentIsolationAllowedTrafficSourceKind                 = "What the source names: one environment, or a project."
	environmentIsolationAllowedTrafficSourceID                   = "ID of the environment or the project, in the same organization."

	environmentNetworkIsolationStatusDescription         = "Reads whether Qovery applies an environment's network isolation now, and the reason for that state. Read it in a `check` block, so a state other than `APPLIED` warns instead of failing the plan: see the [network isolation guide](" + networkIsolationGuideURL + ")."
	environmentNetworkIsolationStatusIsolatedDescription = "Whether the environment asks for network isolation, as its `isolated` setting says. It is not what Qovery applies: `state` tells that."
	environmentNetworkIsolationStatusStateDescription    = "Whether the environment's network isolation is applied: `APPLIED` only when the last successful deploy or restart applied the current rules."
	environmentNetworkIsolationStatusReasonDescription   = "Why the state is what it is, as Qovery sends it. Null when `state` is `APPLIED`, except on a catalog-managed cluster, where it is `BASE_POLICY_ONLY`."
)

// Annotations and labels groups.
const (
	annotationsGroupAnnotationsDescription = "Kubernetes annotations of the group, as a map of key to value."
	annotationsGroupScopesDescription      = "Kubernetes resources the annotations apply to."
	labelsGroupLabelsDescription           = "Kubernetes labels of the group."
	labelsGroupLabelKeyDescription         = "Key of the label."
	labelsGroupLabelValueDescription       = "Value of the label."
	labelsGroupLabelPropagateDescription   = "Whether Qovery also applies the label to the cloud provider resources, for example as AWS tags or GCP labels."
)

// annotationsGroupScopes lists the scopes the Qovery API accepts.
var annotationsGroupScopes = clientEnumToStringArray(qovery.AllowedOrganizationAnnotationsGroupScopeEnumEnumValues)

// API token.
const (
	apiTokenRoleIDDescription = "ID of the role that sets the permissions of the token, built-in or custom."
	apiTokenTokenDescription  = "Value of the API token."
)

// Cloud provider credentials.
const (
	credentialsAWSAccessKeyIDDescription              = "AWS access key ID."
	credentialsAWSSecretAccessKeyDescription          = "AWS secret access key."
	credentialsAWSRoleARNDescription                  = "ARN of the AWS IAM role Qovery assumes, for example `arn:aws:iam::123456789012:role/QoveryRole`."
	credentialsGCPJSONKeyDescription                  = "JSON key of the GCP service account."
	credentialsGCPServiceAccountEmailDescription      = "Email of the GCP service account Qovery impersonates through Workload Identity Federation, for example `qovery@my-project.iam.gserviceaccount.com`."
	credentialsGCPWorkloadIdentityProviderDescription = "Full resource name of the Workload Identity Federation provider, for example `projects/123456789/locations/global/workloadIdentityPools/my-pool/providers/my-provider`."
	credentialsScalewayAccessKeyDescription           = "Scaleway API access key."
	credentialsScalewaySecretKeyDescription           = "Scaleway API secret key."
	credentialsScalewayProjectIDDescription           = "ID of the Scaleway project."
)

// Container registry and helm repository.
const (
	registryURLDescription                       = "URL of the container registry, for example `https://docker.io` for Docker Hub."
	registryKindDescription                      = "Kind of the container registry."
	registryRegionDescription                    = "Region of the registry, for example `us-east-1` or `fr-par`."
	registryUsernameDescription                  = "Username Qovery authenticates with."
	registryPasswordDescription                  = "Password or access token of `username`."
	helmRepositoryURLDescription                 = "URL of the helm repository, for example `https://charts.example.com`."
	helmRepositoryKindDescription                = "Kind of the helm repository."
	helmRepositorySkipTLSVerificationDescription = "Whether Qovery skips the verification of the TLS certificate of the repository."

	// registryWorkloadIdentityNote marks the config keys of a GCP registry that authenticates
	// through Workload Identity Federation.
	registryWorkloadIdentityNote = " Used by `" + string(registry.KindGcpArtifactRegistry) + "` with `gcp_credentials_type`."
)

// Blueprint.
const (
	blueprintCatalogEntryDescription = "Catalog entry of the blueprint, as `<provider>/<service_family>/<service_version>`, for example `AWS/postgres/17`."
	blueprintTagDescription          = "Catalog release of the blueprint, for example `AWS/postgres/17/4.1.0`."
	blueprintVariablesDescription    = "Variables of the blueprint, as a map of name to value."
	blueprintServiceIDDescription    = "ID of the terraform or helm service that runs the blueprint."
	blueprintServiceTypeDescription  = "Type of the service that runs the blueprint: `" + string(blueprint.ServiceTypeTerraform) + "` or `" + string(blueprint.ServiceTypeHelm) + "`."
	blueprintCatalogURLDescription   = "URL of the blueprint catalog entry."
)

// Custom role.
const (
	customRoleClusterPermissionsDescription     = "Permissions of the role on clusters."
	customRoleClusterIDDescription              = "ID of the cluster."
	customRoleClusterPermissionDescription      = "Permission of the role on the cluster."
	customRoleProjectPermissionsDescription     = "Permissions of the role on projects."
	customRoleProjectIDDescription              = "ID of the project."
	customRoleIsAdminDescription                = "Whether the role has admin rights on the whole project."
	customRoleEnvironmentPermissionsDescription = "Permissions of the role on each environment type of the project."
	customRoleEnvironmentTypeDescription        = "Environment type."
	customRoleEnvironmentPermissionDescription  = "Permission of the role on the environments of this type."
	customRoleShellDescription                  = "Whether the role can open a shell on the services of this environment type, with `qovery shell` or from the console. Cannot be `true` with `NO_ACCESS`."
	customRolePortForwardDescription            = "Whether the role can port-forward to the services of this environment type, with `qovery port-forward`. Cannot be `true` with `NO_ACCESS`."
	customRoleRemoteAccessUnsetDescription      = " When not set, it follows the level on each apply: `true` from `DEPLOYER` upward, `false` below."
)

// Deployment and deployment stage.
const (
	deploymentIDDescription            = "ID of the deployment, as a UUID."
	deploymentEnvironmentIDDescription = "ID of the environment to deploy."
	deploymentVersionDescription       = "Version of the deployment, as a UUID."
	deploymentDesiredStateDescription  = "Desired state of the environment."
	deploymentReadsNothingNote         = " Always `null`: this data source reads nothing from Qovery."
	deploymentStageIsAfterDescription  = "ID of the deployment stage this stage moves right after."
	deploymentStageIsBeforeDescription = "ID of the deployment stage this stage moves right before."

	// deploymentStageOrderNotReturnedNote documents is_after and is_before, which the resource
	// keeps from the state.
	deploymentStageOrderNotReturnedNote = " The API does not return it, so a reorder made outside Terraform does not show up in the plan."
)

// Git token.
const (
	gitTokenTypeDescription               = "Git provider of the token."
	gitTokenBitbucketWorkspaceDescription = "Bitbucket workspace the token has access to."
	gitTokenTokenDescription              = "Value of the token: a personal access token or an app token of the git provider."
)

// Organization and organization member.
const (
	organizationPlanDescription          = "Subscription plan of the organization."
	organizationMemberIDDescription      = "ID of the member: the invitation ID while the invitation is pending, then the user ID."
	organizationMemberEmailDescription   = "Email of the member."
	organizationMemberRoleIDDescription  = "ID of the role of the member, built-in or custom."
	organizationMemberRoleIDsDescription = "IDs of the roles of the member, built-in or custom: between 1 and 10 roles."
	organizationMemberUserIDDescription  = "User ID of the member, `null` until the invitation is accepted."
	organizationMemberStatusDescription  = "Status of the invitation: `" + member.StatusPending + "`, `" + member.StatusExpired + "` or `" + member.StatusAccepted + "`."
)
