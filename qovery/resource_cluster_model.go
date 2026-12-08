package qovery

import (
	"context"
	"fmt"
	"net"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/client"
)

const (
	featureKeyVpcSubnet      = "vpc_subnet"
	featureIdVpcSubnet       = "VPC_SUBNET"
	featureKeyStaticIP       = "static_ip"
	featureIdStaticIP        = "STATIC_IP"
	featureKeyNatGateways    = "nat_gateways"
	featureIdNatGateway      = "NAT_GATEWAY"
	featureIdExistingVpc     = "EXISTING_VPC"
	featureKeyExistingVpc    = "existing_vpc"
	featureIdKarpenter       = "KARPENTER"
	featureKeyKarpenter      = "karpenter"
	featureKeyGcpExistingVpc = "gcp_existing_vpc"
	featureKeyGkeKmsKey      = "gke_kms_key"
	featureIdGkeKmsKey       = "GKE_KMS_KEY"

	// Infrastructure charts parameter keys
	infraChartsNginxKey         = "nginx_parameters"
	infraChartsCertManagerKey   = "cert_manager_parameters"
	infraChartsMetalLbKey       = "metal_lb_parameters"
	infraChartsEksAnywhereKey   = "eks_anywhere_parameters"
	infraChartsClusterBackupKey = "cluster_backup"
)

type Cluster struct {
	Id                             types.String `tfsdk:"id"`
	OrganizationId                 types.String `tfsdk:"organization_id"`
	CredentialsId                  types.String `tfsdk:"credentials_id"`
	Name                           types.String `tfsdk:"name"`
	CloudProvider                  types.String `tfsdk:"cloud_provider"`
	Region                         types.String `tfsdk:"region"`
	Description                    types.String `tfsdk:"description"`
	KubernetesMode                 types.String `tfsdk:"kubernetes_mode"`
	InstanceType                   types.String `tfsdk:"instance_type"`
	DiskSize                       types.Int64  `tfsdk:"disk_size"`
	MinRunningNodes                types.Int64  `tfsdk:"min_running_nodes"`
	MaxRunningNodes                types.Int64  `tfsdk:"max_running_nodes"`
	Production                     types.Bool   `tfsdk:"production"`
	Features                       types.Object `tfsdk:"features"`
	Keda                           types.Object `tfsdk:"keda"`
	RoutingTables                  types.Set    `tfsdk:"routing_table"`
	State                          types.String `tfsdk:"state"`
	AdvancedSettingsJson           types.String `tfsdk:"advanced_settings_json"`
	Kubeconfig                     types.String `tfsdk:"kubeconfig"`
	InfrastructureOutputs          types.Object `tfsdk:"infrastructure_outputs"`
	InfrastructureChartsParameters types.Object `tfsdk:"infrastructure_charts_parameters"`
	LabelsGroupIds                 types.Set    `tfsdk:"labels_group_ids"`
	SecretManagerAccesses          types.Set    `tfsdk:"secret_manager_accesses"`
	UsingWideCredentials           types.Object `tfsdk:"using_wide_credentials"`
}

func (c Cluster) hasFeaturesDiff(state *Cluster) bool {
	clusterFeatures, _ := toQoveryClusterFeatures(c.Features, ToString(c.KubernetesMode), ToString(c.CloudProvider))
	stateFeature, _ := toQoveryClusterFeatures(state.Features, ToString(state.KubernetesMode), ToString(state.CloudProvider))
	if len(clusterFeatures) != len(stateFeature) {
		return true
	}

	stateFeaturesByID := make(map[string]any)
	for _, sf := range stateFeature {
		value := sf.GetValue()
		stateFeaturesByID[sf.GetId()] = value.GetActualInstance()
	}

	for _, cf := range clusterFeatures {
		value := cf.GetValue()
		if stateValue, ok := stateFeaturesByID[cf.GetId()]; !ok || !reflect.DeepEqual(stateValue, value.GetActualInstance()) {
			return true
		}
	}
	return false
}

// hasKedaDiff reports whether the keda configuration changed between plan and
// state. KEDA installs/removes the operator on the cluster, which only takes
// effect on a (re)deploy gated by ClusterUpsertParams.ForceUpdate — so a toggle
// must force a deploy, otherwise EditCluster saves it but it is never applied.
func (c Cluster) hasKedaDiff(state *Cluster) bool {
	return !c.Keda.Equal(state.Keda)
}

func (c Cluster) hasRoutingTableDiff(state *Cluster) bool {
	clusterRoutes := toClusterRouteList(c.RoutingTables).toUpsertRequest().Routes
	stateRoutes := toClusterRouteList(state.RoutingTables).toUpsertRequest().Routes
	if len(clusterRoutes) != len(stateRoutes) {
		return true
	}

	stateRoutesByDestination := make(map[string]ClusterRoute)
	for _, sr := range stateRoutes {
		stateRoutesByDestination[sr.Destination] = fromClusterRoute(sr)
	}

	for _, cr := range clusterRoutes {
		stateRoute, ok := stateRoutesByDestination[cr.Destination]
		if !ok {
			return true
		}

		clusterRoute := fromClusterRoute(cr)
		if stateRoute.Description != clusterRoute.Description || stateRoute.Destination != clusterRoute.Destination || stateRoute.Target != clusterRoute.Target {
			return true
		}
	}
	return false
}

func (c Cluster) hasSecretManagerAccessesDiff(state *Cluster) bool {
	// Opt-in attribute: if not set in config, don't force an update.
	if c.SecretManagerAccesses.IsNull() || c.SecretManagerAccesses.IsUnknown() {
		return false
	}
	if state.SecretManagerAccesses.IsNull() || state.SecretManagerAccesses.IsUnknown() {
		return len(c.SecretManagerAccesses.Elements()) > 0
	}
	return !c.SecretManagerAccesses.Equal(state.SecretManagerAccesses)
}

// hasWideCredentialsDiff reports whether using_wide_credentials was added or removed: turning
// restrictive permissions on or off changes the permissions the cluster is deployed with. A change
// of the account or of the slack webhook inside the block does not redeploy.
func (c Cluster) hasWideCredentialsDiff(state *Cluster) bool {
	return c.UsingWideCredentials.IsNull() != state.UsingWideCredentials.IsNull()
}

func (c Cluster) hasInfraChartsParamsDiff(state *Cluster) bool {
	if c.InfrastructureChartsParameters.IsNull() || c.InfrastructureChartsParameters.IsUnknown() {
		return !state.InfrastructureChartsParameters.IsNull() && !state.InfrastructureChartsParameters.IsUnknown()
	}
	if state.InfrastructureChartsParameters.IsNull() || state.InfrastructureChartsParameters.IsUnknown() {
		return true
	}
	// Compare the object values
	return !c.InfrastructureChartsParameters.Equal(state.InfrastructureChartsParameters)
}

// hasClusterSpecDiff reports whether any deploy-affecting cluster spec attribute
// changed between plan and state. Qovery persists these on EditCluster but only
// applies them to the running cluster on a (re)deploy, which is gated by
// ClusterUpsertParams.ForceUpdate — so a change here must force a deploy, otherwise
// the edit is saved but silently not applied. Metadata-only attributes (name,
// description, production) are intentionally excluded: they apply without a
// redeploy. In particular, `production` is metadata-only on edit: at create it
// derives advanced-settings defaults and domain kind (InfrastructureProviderService.kt:264,466),
// but at edit q-core's KubernetesProviderDomain.update persists it without
// re-deriving any deploy-affecting settings.
func (c Cluster) hasClusterSpecDiff(state *Cluster) bool {
	return !c.InstanceType.Equal(state.InstanceType) ||
		!c.DiskSize.Equal(state.DiskSize) ||
		!c.MinRunningNodes.Equal(state.MinRunningNodes) ||
		!c.MaxRunningNodes.Equal(state.MaxRunningNodes) ||
		!c.KubernetesMode.Equal(state.KubernetesMode) ||
		!sameStringSetElements(c.LabelsGroupIds, state.LabelsGroupIds)
}

// sameStringSetElements compares two string sets by content, so null and [] are equal: going
// from an omitted labels_group_ids to [] changes nothing on the cluster and must not redeploy it.
func sameStringSetElements(a, b types.Set) bool {
	aValues, bValues := ToStringArrayFromSet(a), ToStringArrayFromSet(b)
	if len(aValues) != len(bValues) {
		return false
	}
	inA := make(map[string]struct{}, len(aValues))
	for _, v := range aValues {
		inA[v] = struct{}{}
	}
	for _, v := range bValues {
		if _, ok := inA[v]; !ok {
			return false
		}
	}
	return true
}

func (c Cluster) toUpsertClusterRequest(state *Cluster) (*client.ClusterUpsertParams, error) {
	cloudProvider, err := qovery.NewCloudProviderEnumFromValue(ToString(c.CloudProvider))
	if err != nil {
		return nil, err
	}
	cloudVendor, err := qovery.NewCloudVendorEnumFromValue(ToString(c.CloudProvider))
	if err != nil {
		return nil, err
	}

	kubernetesMode, err := qovery.NewKubernetesEnumFromValue(ToString(c.KubernetesMode))
	if err != nil {
		return nil, err
	}

	routingTable := toClusterRouteList(c.RoutingTables)

	// Handle PARTIALLY_MANAGED (EKS Anywhere) mode validations
	isPartiallyManaged := kubernetesMode != nil && *kubernetesMode == qovery.KUBERNETESENUM_PARTIALLY_MANAGED

	// Convert infrastructure charts parameters
	var infraChartsParams *qovery.ClusterInfrastructureChartsParameters
	if !c.InfrastructureChartsParameters.IsNull() && !c.InfrastructureChartsParameters.IsUnknown() {
		infraChartsParams, err = toQoveryInfrastructureChartsParameters(c.InfrastructureChartsParameters)
		if err != nil {
			return nil, errors.Wrap(err, "failed to parse infrastructure_charts_parameters")
		}
	}

	// Validation for PARTIALLY_MANAGED mode
	if isPartiallyManaged {
		// kubeconfig is required for PARTIALLY_MANAGED
		if c.Kubeconfig.IsNull() || c.Kubeconfig.IsUnknown() || c.Kubeconfig.ValueString() == "" {
			return nil, errors.New("kubeconfig is required when kubernetes_mode is PARTIALLY_MANAGED (EKS Anywhere)")
		}

		// KEDA is not applicable for PARTIALLY_MANAGED: convertResponseToCluster reads it as
		// disabled, so enabling it would yield "inconsistent result after apply". Disabled, the
		// schema default, is what such a cluster has.
		if keda := toQoveryClusterKeda(c.Keda); keda != nil && keda.Enabled {
			return nil, errors.New("keda is not supported when kubernetes_mode is PARTIALLY_MANAGED (EKS Anywhere)")
		}

		// infrastructure_charts_parameters is required for PARTIALLY_MANAGED
		if infraChartsParams == nil {
			return nil, errors.New("infrastructure_charts_parameters is required when kubernetes_mode is PARTIALLY_MANAGED (EKS Anywhere)")
		}

		// Validate that metal_lb_parameters.ip_address_pools is not empty
		if infraChartsParams.MetalLbParameters == nil || len(infraChartsParams.MetalLbParameters.IpAddressPools) == 0 {
			return nil, errors.New("infrastructure_charts_parameters.metal_lb_parameters.ip_address_pools is required and must not be empty for PARTIALLY_MANAGED mode")
		}

		// Features are not allowed for PARTIALLY_MANAGED mode
		if !c.Features.IsNull() && !c.Features.IsUnknown() {
			featuresAttrs := c.Features.Attributes()
			// Check if any feature is actually set (not just defaults)
			hasNonDefaultFeatures := false

			if vpcSubnet, ok := featuresAttrs[featureKeyVpcSubnet]; ok {
				if !vpcSubnet.IsNull() && !vpcSubnet.IsUnknown() {
					vpcSubnetStr := vpcSubnet.(types.String).ValueString()
					if vpcSubnetStr != "" && vpcSubnetStr != clusterFeatureVpcSubnetDefault {
						hasNonDefaultFeatures = true
					}
				}
			}
			if staticIP, ok := featuresAttrs[featureKeyStaticIP]; ok {
				if !staticIP.IsNull() && !staticIP.IsUnknown() && staticIP.(types.Bool).ValueBool() {
					hasNonDefaultFeatures = true
				}
			}
			if existingVpc, ok := featuresAttrs[featureKeyExistingVpc]; ok {
				if !existingVpc.IsNull() && !existingVpc.IsUnknown() {
					// Check if existing_vpc has actual content (aws_vpc_eks_id is required)
					existingVpcObj := existingVpc.(types.Object)
					if !existingVpcObj.IsNull() && len(existingVpcObj.Attributes()) > 0 {
						if vpcId, hasVpcId := existingVpcObj.Attributes()["aws_vpc_eks_id"]; hasVpcId {
							if !vpcId.IsNull() && !vpcId.IsUnknown() {
								hasNonDefaultFeatures = true
							}
						}
					}
				}
			}
			if karpenter, ok := featuresAttrs[featureKeyKarpenter]; ok {
				if !karpenter.IsNull() && !karpenter.IsUnknown() {
					// Check if karpenter has actual content. Every attribute is checked rather
					// than a single required one, so the check does not depend on which
					// attributes the karpenter block happens to require.
					karpenterObj := karpenter.(types.Object)
					if !karpenterObj.IsNull() {
						for _, attribute := range karpenterObj.Attributes() {
							if !attribute.IsNull() && !attribute.IsUnknown() {
								hasNonDefaultFeatures = true
								break
							}
						}
					}
				}
			}
			if gkeKmsKey, ok := featuresAttrs[featureKeyGkeKmsKey]; ok {
				if !gkeKmsKey.IsNull() && !gkeKmsKey.IsUnknown() && gkeKmsKey.(types.String).ValueString() != "" {
					hasNonDefaultFeatures = true
				}
			}

			if hasNonDefaultFeatures {
				return nil, errors.New("features (vpc_subnet, static_ip, existing_vpc, karpenter, gke_kms_key) are not supported when kubernetes_mode is PARTIALLY_MANAGED (EKS Anywhere)")
			}
		}
	} else if infraChartsParams != nil {
		// infrastructure_charts_parameters should not be set for non-PARTIALLY_MANAGED modes
		return nil, errors.New("infrastructure_charts_parameters is only supported when kubernetes_mode is PARTIALLY_MANAGED (EKS Anywhere)")
	}

	features, err := toQoveryClusterFeatures(c.Features, ToString(c.KubernetesMode), ToString(c.CloudProvider))
	if err != nil {
		return nil, err
	}

	// For PARTIALLY_MANAGED mode, clear features to avoid sending them to API
	if isPartiallyManaged {
		features = nil
	}

	karpenterEnabled := false
	for _, f := range features {
		if f.Id != nil && *f.Id == featureIdKarpenter {
			if state != nil && !IsKarpenterAlreadyInstalled(state) {
				return nil, errors.New("It is not possible to migrate to Karpenter using terraform")
			}
			karpenterEnabled = true
			break
		}
	}

	// Validation: Require Karpenter for new EKS clusters
	if state == nil { // This is a new cluster creation
		isAWS := ToString(c.CloudProvider) == "AWS"
		isManaged := kubernetesMode != nil && *kubernetesMode == qovery.KUBERNETESENUM_MANAGED

		if isAWS && isManaged {
			if !karpenterEnabled {
				return nil, errors.New("Karpenter is required for new EKS (AWS MANAGED) clusters. Please configure the Karpenter feature in the cluster configuration")
			}
		}
	}

	// The cloud provider info request sets both the credentials and the wide-scope account: q-core
	// clears the wide-scope account when the request omits it, so the request always carries it.
	// It is also the only way to change the wide-scope account of an existing cluster.
	wideScopeCloudAccountID := wideCredentialsCloudAccountID(c.UsingWideCredentials)
	var clusterCloudProviderRequest *qovery.ClusterCloudProviderInfoRequest
	if state == nil || c.CredentialsId != state.CredentialsId || !wideScopeCloudAccountID.Equal(wideCredentialsCloudAccountID(state.UsingWideCredentials)) {
		clusterCloudProviderRequest = &qovery.ClusterCloudProviderInfoRequest{
			CloudProvider: cloudProvider,
			Region:        ToStringPointer(c.Region),
			Credentials: &qovery.ClusterCloudProviderInfoCredentials{
				Id:   ToStringPointer(c.CredentialsId),
				Name: ToStringPointer(c.Name),
			},
		}
		if !wideScopeCloudAccountID.IsNull() && !wideScopeCloudAccountID.IsUnknown() {
			clusterCloudProviderRequest.WidePermissionCredentials = &qovery.ClusterCloudProviderInfoCredentials{
				Id:   ToStringPointer(wideScopeCloudAccountID),
				Name: ToStringPointer(c.Name),
			}
		}
	}

	secretManagerAccesses, err := toQoverySecretManagerAccessRequests(c.SecretManagerAccesses)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse secret_manager_accesses")
	}

	// A new cluster never forces a deploy: either it is not deployed yet, so updateClusterStatus
	// deploys it anyway, or it is self-managed, which q-core marks DEPLOYED on creation and refuses
	// to deploy unless the Qovery Operator manages it.
	forceUpdate := state != nil && (c.hasFeaturesDiff(state) || c.hasRoutingTableDiff(state) || c.hasInfraChartsParamsDiff(state) || c.hasClusterSpecDiff(state) || c.hasSecretManagerAccessesDiff(state) || c.hasKedaDiff(state) || c.hasWideCredentialsDiff(state))

	desiredState, err := qovery.NewClusterStateEnumFromValue(ToString(c.State))
	if err != nil {
		return nil, err
	}

	// When Karpenter is enabled, these fields are managed by Karpenter — don't send them to the API.
	var instanceType *string
	var diskSize *int32
	var minRunningNodes *int32
	var maxRunningNodes *int32
	if !karpenterEnabled {
		instanceType = ToStringPointer(c.InstanceType)
		diskSize = ToInt64Pointer(c.DiskSize)
		minRunningNodes = ToInt32Pointer(c.MinRunningNodes)
		maxRunningNodes = ToInt32Pointer(c.MaxRunningNodes)
	}

	// Terraform owns the whole list: on update, a null or empty labels_group_ids sends [] so the
	// API detaches every labels group (an omitted field keeps them). On create the field is only
	// sent when non-empty: q-core rejects any labels_groups field, even [], on clusters other
	// than AWS EKS, after the cluster is already saved.
	var labelsGroups []qovery.ClusterLabelsGroup
	if !c.LabelsGroupIds.IsUnknown() {
		ids := ToStringArrayFromSet(c.LabelsGroupIds)
		if len(ids) > 0 || state != nil {
			labelsGroups = make([]qovery.ClusterLabelsGroup, 0, len(ids))
			for _, id := range ids {
				labelsGroups = append(labelsGroups, qovery.ClusterLabelsGroup{Id: &id})
			}
		}
	}

	return &client.ClusterUpsertParams{
		ClusterCloudProviderRequest: clusterCloudProviderRequest,
		ClusterRequest: qovery.ClusterRequest{
			Name:                           ToString(c.Name),
			CloudProvider:                  *cloudVendor,
			CloudProviderCredentials:       clusterCloudProviderRequest,
			Region:                         ToString(c.Region),
			Description:                    ToStringPointer(c.Description),
			Kubernetes:                     kubernetesMode,
			InstanceType:                   instanceType,
			DiskSize:                       diskSize,
			MinRunningNodes:                minRunningNodes,
			MaxRunningNodes:                maxRunningNodes,
			Production:                     ToBoolPointer(c.Production),
			Features:                       features,
			Keda:                           toQoveryClusterKeda(c.Keda),
			InfrastructureChartsParameters: infraChartsParams,
			LabelsGroups:                   labelsGroups,
			SecretManagerAccesses:          secretManagerAccesses,
			WidePermissions:                toQoveryWidePermissions(c.UsingWideCredentials, state != nil),
		},
		ClusterRoutingTable:  routingTable.toUpsertRequest(),
		AdvancedSettingsJson: ToString(c.AdvancedSettingsJson),
		ForceUpdate:          forceUpdate,
		DesiredState:         *desiredState,
	}, nil
}

// IsKarpenterAlreadyInstalled reports whether the prior state has Karpenter enabled. It reads the
// karpenter object instead of converting the state into a request: the state holds what the API
// returned, which the write validation may reject (q-core accepts GPU node pool requirements the
// provider refuses to send), and a conversion error must not read as Karpenter being absent.
func IsKarpenterAlreadyInstalled(state *Cluster) bool {
	if state == nil || state.Features.IsNull() || state.Features.IsUnknown() || ToString(state.KubernetesMode) == "K3S" {
		return false
	}

	karpenter, ok := state.Features.Attributes()[featureKeyKarpenter].(types.Object)
	return ok && !karpenter.IsNull() && !karpenter.IsUnknown()
}

// responseHasKarpenter reports whether the API cluster response has the Karpenter feature enabled.
func responseHasKarpenter(features []qovery.ClusterFeatureResponse) bool {
	for _, f := range features {
		if f.Id != nil && *f.Id == featureIdKarpenter {
			return true
		}
	}
	return false
}

// clusterReadMode distinguishes the two callers of the API -> Terraform conversion, which need
// different amounts of the API response.
//
// The resource must stay symmetric between apply and import: ImportStateVerify compares the two
// states attribute by attribute, so import may only store node pool overrides that an apply would
// also store. The data source is read-only — no plan to be consistent with and no diff to keep
// quiet — so it reports every Karpenter node pool with where it runs.
type clusterReadMode int

const (
	clusterReadModeResource clusterReadMode = iota
	clusterReadModeDataSource
)

func convertResponseToCluster(ctx context.Context, res *client.ClusterResponse, initialPlan Cluster) Cluster {
	return convertResponseToClusterWithMode(ctx, res, initialPlan, clusterReadModeResource)
}

// convertResponseToClusterForDataSource converts an API response for the read-only cluster data
// source, which reports the full API truth rather than mirroring what an apply would store.
func convertResponseToClusterForDataSource(ctx context.Context, res *client.ClusterResponse, config Cluster) Cluster {
	return convertResponseToClusterWithMode(ctx, res, config, clusterReadModeDataSource)
}

func convertResponseToClusterWithMode(ctx context.Context, res *client.ClusterResponse, initialPlan Cluster, mode clusterReadMode) Cluster {
	routingTable := fromClusterRoutingTable(res.ClusterRoutingTable)

	// Check if cluster is PARTIALLY_MANAGED (EKS Anywhere)
	isPartiallyManaged := res.ClusterResponse.Kubernetes != nil &&
		*res.ClusterResponse.Kubernetes == qovery.KUBERNETESENUM_PARTIALLY_MANAGED

	labelsGroupIds := make([]attr.Value, 0, len(res.ClusterResponse.LabelsGroups))
	for _, lg := range res.ClusterResponse.LabelsGroups {
		if lg.Id != nil {
			labelsGroupIds = append(labelsGroupIds, types.StringValue(*lg.Id))
		}
	}

	// routing_table and labels_group_ids always report the API value. The prior value only
	// decides whether "none" is stored as null or []; the data source has no plan to match and
	// reports "none" as [].
	routingTablePrior := initialPlan.RoutingTables
	labelsGroupIdsPrior := initialPlan.LabelsGroupIds
	if mode == clusterReadModeDataSource {
		routingTablePrior = types.SetValueMust(types.ObjectType{AttrTypes: clusterRouteAttrTypes}, []attr.Value{})
		labelsGroupIdsPrior = types.SetValueMust(types.StringType, []attr.Value{})
	}

	cluster := Cluster{
		Id:                             FromString(res.ClusterResponse.Id),
		CredentialsId:                  FromStringPointer(res.ClusterInfo.Credentials.Id),
		OrganizationId:                 FromString(res.OrganizationID),
		Name:                           FromString(res.ClusterResponse.Name),
		CloudProvider:                  fromClientEnum(res.ClusterResponse.CloudProvider),
		Region:                         FromString(res.ClusterResponse.Region),
		Description:                    FromStringPointer(res.ClusterResponse.Description),
		KubernetesMode:                 fromClientEnumPointer(res.ClusterResponse.Kubernetes),
		Production:                     FromBoolPointer(res.ClusterResponse.Production),
		State:                          fromClientEnumPointer(res.ClusterResponse.Status),
		AdvancedSettingsJson:           FromString(res.AdvancedSettingsJson),
		InfrastructureChartsParameters: fromQoveryInfrastructureChartsParameters(res.ClusterResponse.InfrastructureChartsParameters),
		LabelsGroupIds:                 setFromAPIElements(types.StringType, labelsGroupIdsPrior, labelsGroupIds),
		SecretManagerAccesses:          fromQoverySecretManagerAccesses(ctx, res.ClusterResponse.SecretManagerAccesses, initialPlan.SecretManagerAccesses),
		UsingWideCredentials:           fromQoveryWidePermissions(res.ClusterResponse.WidePermissions, res.ClusterInfo, initialPlan.UsingWideCredentials, mode),
	}

	cluster.InstanceType, cluster.DiskSize, cluster.MinRunningNodes, cluster.MaxRunningNodes = clusterNodeSizingFromResponse(res.ClusterResponse, initialPlan, mode)

	// PARTIALLY_MANAGED (EKS Anywhere) clusters support no feature, no KEDA and no route. The
	// features and keda defaults stand for that, which is what the schema plans for them.
	if isPartiallyManaged {
		cluster.Features = clusterFeaturesDefault()
		cluster.Keda = clusterKedaDefault()
		cluster.RoutingTables = types.SetNull(types.ObjectType{AttrTypes: clusterRouteAttrTypes})
		cluster.InfrastructureOutputs = types.ObjectNull(clusterInfrastructureOutputsAttrTypes)
		// Preserve kubeconfig from initialPlan - it's fetched separately via API in Read operation
		cluster.Kubeconfig = initialPlan.Kubeconfig
	} else {
		cluster.Features = clusterFeaturesFromResponse(res.ClusterResponse.Features, initialPlan.Features, mode)
		cluster.Keda = fromQoveryClusterKeda(res.ClusterResponse.Keda)
		cluster.RoutingTables = routingTable.toTerraformSet(routingTablePrior)
		cluster.InfrastructureOutputs = fromQoveryClusterOutput(res.ClusterResponse.InfrastructureOutputs, initialPlan.InfrastructureOutputs)
		// Kubeconfig is not applicable for non-PARTIALLY_MANAGED clusters
		cluster.Kubeconfig = types.StringNull()
	}

	return cluster
}

// clusterNodeSizingFromResponse reads instance_type, disk_size, min_running_nodes and
// max_running_nodes.
//
// On a cluster whose node group Qovery sizes from the request, the resource reads the API value,
// so a change made outside Terraform shows up in the plan. On any other cluster Qovery ignores
// these values and the API reports what it derives: "KARPENTER" or "AUTO_PILOT" as the instance
// type, and node counts that change from one read to the next (MaxInt32 right after a create, the
// request default after an edit). There the resource keeps the planned or recorded value, and
// reads the API only when it has none, e.g. on create or import: an unstable sentinel would
// otherwise show as a difference, or fail an apply as an inconsistent result. A partially managed
// cluster has no node group, so the resource never reads these values from the API.
//
// The data source has no plan to be consistent with and reports the API values as they are.
func clusterNodeSizingFromResponse(res *qovery.Cluster, prior Cluster, mode clusterReadMode) (instanceType types.String, diskSize, minRunningNodes, maxRunningNodes types.Int64) {
	instanceType = FromStringPointer(res.InstanceType)
	diskSize = FromInt32Pointer(res.DiskSize)
	minRunningNodes = FromInt32Pointer(res.MinRunningNodes)
	maxRunningNodes = FromInt32Pointer(res.MaxRunningNodes)

	kubernetesMode := clusterKubernetesModeDefault
	if res.Kubernetes != nil {
		kubernetesMode = string(*res.Kubernetes)
	}
	sizing := clusterNodeSizingFor(string(res.CloudProvider), kubernetesMode, responseHasKarpenter(res.Features))
	if mode == clusterReadModeDataSource || sizing == clusterNodeSizingNodeGroup {
		return instanceType, diskSize, minRunningNodes, maxRunningNodes
	}

	if kubernetesMode == string(qovery.KUBERNETESENUM_PARTIALLY_MANAGED) {
		instanceType = types.StringNull()
		diskSize, minRunningNodes, maxRunningNodes = types.Int64Null(), types.Int64Null(), types.Int64Null()
	}
	return knownOr(prior.InstanceType, instanceType), knownOr(prior.DiskSize, diskSize), knownOr(prior.MinRunningNodes, minRunningNodes), knownOr(prior.MaxRunningNodes, maxRunningNodes)
}

// knownOr returns prior when it holds a known value, and fallback otherwise.
func knownOr[T attr.Value](prior, fallback T) T {
	if prior.IsNull() || prior.IsUnknown() {
		return fallback
	}
	return prior
}

// createKedaAttrTypes returns the attribute types for the cluster `keda` nested object.
func createKedaAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled": types.BoolType,
	}
}

// clusterKedaDefault is the keda object of a cluster without KEDA, the schema Default of keda.
// q-core disables KEDA when a request omits it.
func clusterKedaDefault() types.Object {
	return fromQoveryClusterKeda(nil)
}

// clusterNatGatewaysDefault is the nat_gateways object of a cluster that reserves no static
// egress IP, the schema Default of features.nat_gateways.
func clusterNatGatewaysDefault() types.Object {
	return types.ObjectValueMust(createNatGatewaysFeatureAttrTypes(), map[string]attr.Value{
		"static_ips_enabled": types.BoolValue(false),
		"static_ips_count":   types.Int64Value(1),
	})
}

// clusterFeaturesDefault is the features object of a cluster that sets no feature, the schema
// Default of features: the values q-core uses when a request omits a feature.
func clusterFeaturesDefault() types.Object {
	return types.ObjectValueMust(createFeaturesAttrTypes(), map[string]attr.Value{
		featureKeyVpcSubnet:      types.StringValue(clusterFeatureVpcSubnetDefault),
		featureKeyStaticIP:       types.BoolValue(clusterFeatureStaticIPDefault),
		featureKeyNatGateways:    clusterNatGatewaysDefault(),
		featureKeyExistingVpc:    types.ObjectNull(createExistingVpcFeatureAttrTypes()),
		featureKeyGcpExistingVpc: types.ObjectNull(createGcpExistingVpcFeatureAttrTypes()),
		featureKeyKarpenter:      types.ObjectNull(createKarpenterFeatureAttrTypes()),
		featureKeyGkeKmsKey:      types.StringNull(),
	})
}

// toQoveryClusterKeda converts the Terraform `keda` object to the API model.
// Returns nil when the block is absent so the API applies its own default.
func toQoveryClusterKeda(k types.Object) *qovery.ClusterKeda {
	if k.IsNull() || k.IsUnknown() {
		return nil
	}

	enabled := false
	if v, ok := k.Attributes()["enabled"].(types.Bool); ok && !v.IsNull() && !v.IsUnknown() {
		enabled = v.ValueBool()
	}

	return qovery.NewClusterKeda(enabled)
}

// fromQoveryClusterKeda converts the API `keda` model to a Terraform object.
// The API omits `keda` when KEDA is disabled, so a nil pointer maps to the
// disabled shape `{enabled = false}` rather than null. `keda` is Optional+Computed,
// so always returning a known value keeps apply results consistent with the plan
// (a planned `{enabled = false}` must not become null after apply).
func fromQoveryClusterKeda(k *qovery.ClusterKeda) types.Object {
	enabled := false
	if k != nil {
		enabled = k.GetEnabled()
	}

	return types.ObjectValueMust(createKedaAttrTypes(), map[string]attr.Value{
		"enabled": types.BoolValue(enabled),
	})
}

var clusterInfrastructureOutputsAttrTypes = map[string]attr.Type{
	"cluster_name":        types.StringType,
	"cluster_arn":         types.StringType,
	"cluster_self_link":   types.StringType,
	"cluster_oidc_issuer": types.StringType,
	"vpc_id":              types.StringType,
}

// fromQoveryClusterOutput converts the API InfrastructureOutputs to a Terraform Object.
// Falls back to the prior state when the API returns nil or an unrecognized payload: these
// are read-only outputs populated by a successful deploy, and the API can temporarily omit
// them (e.g. when the cluster is in DEPLOYMENT_ERROR), which would otherwise break any
// downstream resource referencing them.
func fromQoveryClusterOutput(
	infrastructureOutputs *qovery.InfrastructureOutputs,
	priorState types.Object,
) types.Object {
	if infrastructureOutputs == nil {
		if clusterOutputHasAnyKnownValue(priorState) {
			return priorState
		}
		return types.ObjectValueMust(clusterInfrastructureOutputsAttrTypes, allNullClusterOutputValues())
	}

	values := allNullClusterOutputValues()

	switch {
	case infrastructureOutputs.AksInfrastructureOutputs != nil:
		out := infrastructureOutputs.AksInfrastructureOutputs
		values["cluster_name"] = types.StringValue(out.ClusterName)
		values["cluster_oidc_issuer"] = types.StringValue(out.ClusterOidcIssuer)

	case infrastructureOutputs.EksInfrastructureOutputs != nil:
		out := infrastructureOutputs.EksInfrastructureOutputs
		values["cluster_name"] = types.StringValue(out.ClusterName)
		values["cluster_arn"] = types.StringValue(out.ClusterArn)
		values["cluster_oidc_issuer"] = types.StringValue(out.ClusterOidcIssuer)
		values["vpc_id"] = types.StringValue(out.VpcId)

	case infrastructureOutputs.GkeInfrastructureOutputs != nil:
		out := infrastructureOutputs.GkeInfrastructureOutputs
		values["cluster_name"] = types.StringValue(out.ClusterName)
		values["cluster_self_link"] = types.StringValue(out.ClusterSelfLink)

	case infrastructureOutputs.KapsuleInfrastructureOutputs != nil:
		out := infrastructureOutputs.KapsuleInfrastructureOutputs
		values["cluster_name"] = types.StringValue(out.ClusterName)

	default:
		if clusterOutputHasAnyKnownValue(priorState) {
			return priorState
		}
	}

	return types.ObjectValueMust(clusterInfrastructureOutputsAttrTypes, values)
}

func allNullClusterOutputValues() map[string]attr.Value {
	return map[string]attr.Value{
		"cluster_name":        types.StringNull(),
		"cluster_arn":         types.StringNull(),
		"cluster_self_link":   types.StringNull(),
		"cluster_oidc_issuer": types.StringNull(),
		"vpc_id":              types.StringNull(),
	}
}

// clusterOutputHasAnyKnownValue reports whether the cluster InfrastructureOutputs object
// holds at least one non-empty string attribute. All cluster output attributes are strings;
// any non-String attr would be a schema bug and is treated as not-yet-known.
func clusterOutputHasAnyKnownValue(o types.Object) bool {
	if o.IsNull() || o.IsUnknown() {
		return false
	}
	for _, v := range o.Attributes() {
		s, ok := v.(types.String)
		if !ok {
			continue
		}
		if !s.IsNull() && !s.IsUnknown() && s.ValueString() != "" {
			return true
		}
	}
	return false
}

// planKarpenterObject digs the karpenter feature out of a planned features object. It returns
// a null object when there is no plan to compare the API response against.
func planKarpenterObject(planFeatures types.Object) types.Object {
	if planFeatures.IsNull() || planFeatures.IsUnknown() {
		return types.ObjectNull(createKarpenterFeatureAttrTypes())
	}
	karpenter, ok := planFeatures.Attributes()[featureKeyKarpenter].(basetypes.ObjectValue)
	if !ok {
		return types.ObjectNull(createKarpenterFeatureAttrTypes())
	}
	return karpenter
}

// clusterFeaturesFromResponse converts the API features to their Terraform representation.
// planFeatures is the planned (or, on a refresh, the prior state) features object: Karpenter node
// pool overrides are only stored when the configuration declares them or when they say something
// the schema defaults would not (see storeNodePoolOverride), so that a block the API returns on
// its own does not become permanent plan noise. Pass a null object when no plan is available,
// e.g. from the data source.
//
// A feature the response omits reads as its default, and so does a response without features:
// features is never null, like its schema Default.
func clusterFeaturesFromResponse(
	clusterFeatures []qovery.ClusterFeatureResponse,
	planFeatures types.Object,
	mode clusterReadMode,
) types.Object {
	attributes := make(map[string]attr.Value)
	attributeTypes := make(map[string]attr.Type)
	hasStaticIPFeature := false
	natGatewaysStaticIPEnabled := false
	var natGatewaysStaticIPCount int32
	hasGcpNatGateways := false
	for _, f := range clusterFeatures {
		if f.Id == nil {
			continue
		}
		switch *f.Id {
		case featureIdVpcSubnet:
			// The API reports no subnet, or an empty one, for a cluster that never set one, such
			// as a self-managed cluster: that is the default subnet, which the schema plans.
			attributes[featureKeyVpcSubnet] = types.StringValue(clusterFeatureVpcSubnetDefault)
			if value := f.GetValueObject().ClusterFeatureStringResponse; value != nil && value.Value != "" {
				attributes[featureKeyVpcSubnet] = types.StringValue(value.Value)
			}
			attributeTypes[featureKeyVpcSubnet] = types.StringType
		case featureIdGkeKmsKey:
			// A GCP cluster without a KMS key reports an empty key: that is no key, i.e. null.
			attributes[featureKeyGkeKmsKey] = types.StringNull()
			if value := f.GetValueObject().ClusterFeatureStringResponse; value != nil && value.Value != "" {
				attributes[featureKeyGkeKmsKey] = types.StringValue(value.Value)
			}
			attributeTypes[featureKeyGkeKmsKey] = types.StringType
		case featureIdNatGateway:
			if f.GetValueObject().ClusterFeatureNatGatewayParametersResponse != nil {
				natGateways := f.GetValueObject().ClusterFeatureNatGatewayParametersResponse.GetValue()
				if gcpNatGateways := natGateways.GetNatGatewayType().ClusterFeatureNatGatewayTypeGcp; gcpNatGateways != nil {
					hasGcpNatGateways = true
					natGatewaysStaticIPEnabled = gcpNatGateways.StaticIpsEnabled
					natGatewaysStaticIPCount = gcpNatGateways.StaticIpsCount
				}
			}
		case featureIdStaticIP:
			hasStaticIPFeature = true
			if f.GetValueObject().ClusterFeatureBooleanResponse != nil {
				attributes[featureKeyStaticIP] = FromBool(f.GetValueObject().ClusterFeatureBooleanResponse.Value)
			} else {
				attributes[featureKeyStaticIP] = basetypes.NewBoolNull()
			}
			attributeTypes[featureKeyStaticIP] = types.BoolType
		case featureIdExistingVpc:
			// GCP existing VPC — check before AWS since they share the same feature ID
			if f.GetValueObject().ClusterFeatureGcpExistingVpcResponse != nil {
				gcpVpc := &f.GetValueObject().ClusterFeatureGcpExistingVpcResponse.Value
				gcpAttrTypes := createGcpExistingVpcFeatureAttrTypes()
				gcpObj, diagnostics := types.ObjectValue(gcpAttrTypes, map[string]attr.Value{
					"vpc_name":                       FromStringPointer(&gcpVpc.VpcName),
					"vpc_project_id":                 FromNullableString(gcpVpc.VpcProjectId),
					"subnetwork_name":                FromNullableString(gcpVpc.SubnetworkName),
					"ip_range_services_name":         FromNullableString(gcpVpc.IpRangeServicesName),
					"ip_range_pods_name":             FromNullableString(gcpVpc.IpRangePodsName),
					"additional_ip_range_pods_names": stringListFromAPI(priorFeatureList(planFeatures, featureKeyGcpExistingVpc, "additional_ip_range_pods_names", mode), gcpVpc.AdditionalIpRangePodsNames),
					"private_nodes":                  types.BoolValue(gcpVpc.GetPrivateNodes()),
				})
				if diagnostics.HasError() {
					panic(fmt.Errorf("bad %s feature: %s", featureKeyGcpExistingVpc, diagnostics.Errors()))
				}
				attributes[featureKeyGcpExistingVpc] = gcpObj
				attributeTypes[featureKeyGcpExistingVpc] = types.ObjectType{AttrTypes: gcpAttrTypes}

				// Set AWS existing_vpc to null since this is a GCP cluster
				existingVpcAttrTypes := createExistingVpcFeatureAttrTypes()
				attributes[featureKeyExistingVpc] = types.ObjectNull(existingVpcAttrTypes)
				attributeTypes[featureKeyExistingVpc] = types.ObjectType{AttrTypes: existingVpcAttrTypes}

				attributes[featureKeyVpcSubnet] = FromStringPointer(&clusterFeatureVpcSubnetDefault)
				attributeTypes[featureKeyVpcSubnet] = types.StringType
				continue
			}

			// AWS existing VPC
			var v *qovery.ClusterFeatureAwsExistingVpc = nil
			if f.GetValueObject().ClusterFeatureAwsExistingVpcResponse != nil {
				v = &f.GetValueObject().ClusterFeatureAwsExistingVpcResponse.Value
			}

			attrTypes := createExistingVpcFeatureAttrTypes()

			if v == nil {
				terraformObjectValue := types.ObjectNull(attrTypes)
				attributes[featureKeyExistingVpc] = terraformObjectValue
				attributeTypes[featureKeyExistingVpc] = terraformObjectValue.Type(context.Background())
				continue
			}

			// The optional subnet lists are Optional only: the API reports [] for a list that was
			// never set, which reads back in the shape of the prior value (null or []).
			optionalList := func(name string, values []string) types.List {
				return stringListFromAPI(priorFeatureList(planFeatures, featureKeyExistingVpc, name, mode), values)
			}
			attrVals := make(map[string]attr.Value)
			attrVals["aws_vpc_eks_id"] = FromStringPointer(&v.AwsVpcEksId)
			attrVals["eks_subnets_zone_a_ids"] = FromStringArray(v.EksSubnetsZoneAIds)
			attrVals["eks_subnets_zone_b_ids"] = FromStringArray(v.EksSubnetsZoneBIds)
			attrVals["eks_subnets_zone_c_ids"] = FromStringArray(v.EksSubnetsZoneCIds)
			attrVals["rds_subnets_zone_a_ids"] = optionalList("rds_subnets_zone_a_ids", v.RdsSubnetsZoneAIds)
			attrVals["rds_subnets_zone_b_ids"] = optionalList("rds_subnets_zone_b_ids", v.RdsSubnetsZoneBIds)
			attrVals["rds_subnets_zone_c_ids"] = optionalList("rds_subnets_zone_c_ids", v.RdsSubnetsZoneCIds)
			attrVals["documentdb_subnets_zone_a_ids"] = optionalList("documentdb_subnets_zone_a_ids", v.DocumentdbSubnetsZoneAIds)
			attrVals["documentdb_subnets_zone_b_ids"] = optionalList("documentdb_subnets_zone_b_ids", v.DocumentdbSubnetsZoneBIds)
			attrVals["documentdb_subnets_zone_c_ids"] = optionalList("documentdb_subnets_zone_c_ids", v.DocumentdbSubnetsZoneCIds)
			attrVals["elasticache_subnets_zone_a_ids"] = optionalList("elasticache_subnets_zone_a_ids", v.ElasticacheSubnetsZoneAIds)
			attrVals["elasticache_subnets_zone_b_ids"] = optionalList("elasticache_subnets_zone_b_ids", v.ElasticacheSubnetsZoneBIds)
			attrVals["elasticache_subnets_zone_c_ids"] = optionalList("elasticache_subnets_zone_c_ids", v.ElasticacheSubnetsZoneCIds)

			attrVals["eks_karpenter_fargate_subnets_zone_a_ids"] = optionalList("eks_karpenter_fargate_subnets_zone_a_ids", v.EksKarpenterFargateSubnetsZoneAIds)
			attrVals["eks_karpenter_fargate_subnets_zone_b_ids"] = optionalList("eks_karpenter_fargate_subnets_zone_b_ids", v.EksKarpenterFargateSubnetsZoneBIds)
			attrVals["eks_karpenter_fargate_subnets_zone_c_ids"] = optionalList("eks_karpenter_fargate_subnets_zone_c_ids", v.EksKarpenterFargateSubnetsZoneCIds)
			// q-core stores false when a request omits it, the schema Default.
			attrVals["eks_create_nodes_in_private_subnet"] = types.BoolValue(v.GetEksCreateNodesInPrivateSubnet())

			terraformObjectValue, diagnostics := types.ObjectValue(attrTypes, attrVals)
			if diagnostics.HasError() {
				panic(fmt.Errorf("bad %s feature: %s", featureKeyExistingVpc, diagnostics.Errors()))
			}
			attributes[featureKeyExistingVpc] = terraformObjectValue
			attributeTypes[featureKeyExistingVpc] = terraformObjectValue.Type(context.Background())

			// tf has a default value for it, but the api does not return this feature , as exiting vpc super seed it
			// So set the default value to match what tf expect and not break existing clients
			attributes[featureKeyVpcSubnet] = FromStringPointer(&clusterFeatureVpcSubnetDefault)
			attributeTypes[featureKeyVpcSubnet] = types.StringType
		case featureIdKarpenter:
			var karpenterParameters *qovery.ClusterFeatureKarpenterParameters = nil
			if f.GetValueObject().ClusterFeatureKarpenterParametersResponse != nil {
				karpenterParameters = &f.GetValueObject().ClusterFeatureKarpenterParametersResponse.Value
			}

			attrTypes := createKarpenterFeatureAttrTypes()
			if karpenterParameters == nil {
				terraformObjectValue := types.ObjectNull(attrTypes)
				attributes[featureKeyKarpenter] = terraformObjectValue
				attributeTypes[featureKeyKarpenter] = terraformObjectValue.Type(context.Background())
				continue
			}

			attrVals := karpenterFeatureAttrValue(karpenterParameters, planKarpenterObject(planFeatures), mode)

			terraformObjectValue, diagnostics := types.ObjectValue(attrTypes, attrVals)
			if diagnostics.HasError() {
				panic(fmt.Errorf("bad %s feature: %s", featureKeyExistingVpc, diagnostics.Errors()))
			}
			attributes[featureKeyKarpenter] = terraformObjectValue
			attributeTypes[featureKeyKarpenter] = terraformObjectValue.Type(context.Background())
		}
	}

	if !hasStaticIPFeature && hasGcpNatGateways {
		// Derive static_ip from the NAT_GATEWAY feature when the STATIC_IP feature is absent.
		attributes[featureKeyStaticIP] = types.BoolValue(natGatewaysStaticIPEnabled)
		attributeTypes[featureKeyStaticIP] = types.BoolType
	}

	// Determine the final static_ip bool (arbitration: STATIC_IP feature wins when present;
	// else derive from NAT enabled flag). We need it before building nat_gateways so we can
	// decide whether to normalize remembered params or emit them verbatim.
	finalStaticIP := false
	if staticIPVal, ok := attributes[featureKeyStaticIP]; ok {
		if bv, ok2 := staticIPVal.(types.Bool); ok2 && !bv.IsNull() && !bv.IsUnknown() {
			finalStaticIP = bv.ValueBool()
		}
	}

	if hasGcpNatGateways {
		natGatewayAttrTypes := createNatGatewaysFeatureAttrTypes()
		var enabled bool
		var count int64
		if finalStaticIP {
			// Verbatim mapping: emit what the API returned.
			enabled = natGatewaysStaticIPEnabled
			count = int64(natGatewaysStaticIPCount)
		} else {
			// static_ip=false: normalize to default to preserve consistency invariant.
			enabled = false
			count = 1
		}
		natGatewayObj, diagnostics := types.ObjectValue(natGatewayAttrTypes, map[string]attr.Value{
			"static_ips_enabled": types.BoolValue(enabled),
			"static_ips_count":   types.Int64Value(count),
		})
		if diagnostics.HasError() {
			panic(fmt.Errorf("bad %s feature: %s", featureKeyNatGateways, diagnostics.Errors()))
		}
		attributes[featureKeyNatGateways] = natGatewayObj
		attributeTypes[featureKeyNatGateways] = types.ObjectType{AttrTypes: natGatewayAttrTypes}
	}

	// All attributes should be fill even if no feature is present.
	// This is mandatory to satisfy the terraform framework schema.

	if attributes[featureKeyVpcSubnet] == nil {
		attributes[featureKeyVpcSubnet] = FromStringPointer(&clusterFeatureVpcSubnetDefault)
		attributeTypes[featureKeyVpcSubnet] = types.StringType
	}

	if attributes[featureKeyStaticIP] == nil {
		defaultFeatureKeyStaticIP := false
		attributes[featureKeyStaticIP] = FromBoolPointer(&defaultFeatureKeyStaticIP)
		attributeTypes[featureKeyStaticIP] = types.BoolType
	}

	if attributes[featureKeyNatGateways] == nil {
		attributes[featureKeyNatGateways] = clusterNatGatewaysDefault()
		attributeTypes[featureKeyNatGateways] = types.ObjectType{AttrTypes: createNatGatewaysFeatureAttrTypes()}
	}

	// featureKeyExistingVpc includes actually 2 entries: featureKeyExistingVpc and featureKeyVpcSubnet
	if attributes[featureKeyExistingVpc] == nil {
		existingVpcAttrTypes := createExistingVpcFeatureAttrTypes()
		attributes[featureKeyExistingVpc] = types.ObjectNull(existingVpcAttrTypes)
		attributeTypes[featureKeyExistingVpc] = attributes[featureKeyExistingVpc].Type(context.Background())
		attributes[featureKeyVpcSubnet] = FromStringPointer(&clusterFeatureVpcSubnetDefault)
		attributeTypes[featureKeyVpcSubnet] = types.StringType
	}

	// create default GCP existing VPC feature if not set yet
	if attributes[featureKeyGcpExistingVpc] == nil {
		gcpVpcAttrTypes := createGcpExistingVpcFeatureAttrTypes()
		attributes[featureKeyGcpExistingVpc] = types.ObjectNull(gcpVpcAttrTypes)
		attributeTypes[featureKeyGcpExistingVpc] = types.ObjectType{AttrTypes: gcpVpcAttrTypes}
	}

	// create default karpenter feature if not set yet
	if attributes[featureKeyKarpenter] == nil {
		attrTypes := createKarpenterFeatureAttrTypes()

		terraformObjectValue := types.ObjectNull(attrTypes)
		attributes[featureKeyKarpenter] = terraformObjectValue
		attributeTypes[featureKeyKarpenter] = terraformObjectValue.Type(context.Background())
	}

	if attributes[featureKeyGkeKmsKey] == nil {
		attributes[featureKeyGkeKmsKey] = basetypes.NewStringNull()
		attributeTypes[featureKeyGkeKmsKey] = types.StringType
	}

	terraformObjectValue, diagnostics := types.ObjectValue(attributeTypes, attributes)
	if diagnostics.HasError() {
		panic(fmt.Errorf("bad cluster feature: %s", diagnostics.Errors()))
	}
	return terraformObjectValue
}

// priorFeatureList returns the list attribute name of the block of the planned (or, on a
// refresh, recorded) features, which gives an empty API list its shape. It is null when the plan
// has no such block. The data source has no plan to match and reads every empty list as [].
func priorFeatureList(planFeatures types.Object, block string, name string, mode clusterReadMode) types.List {
	if mode == clusterReadModeDataSource {
		return emptyStringList()
	}
	blockObject, ok := featureValue(planFeatures, block).(types.Object)
	if !ok || blockObject.IsNull() || blockObject.IsUnknown() {
		return types.ListNull(types.StringType)
	}
	list, ok := blockObject.Attributes()[name].(types.List)
	if !ok {
		return types.ListNull(types.StringType)
	}
	return list
}

// toQoveryClusterFeatures converts the Terraform features object into the API request. The
// result depends on the configuration alone, which is what lets hasFeaturesDiff compare the plan
// and the prior state through it.
func toQoveryClusterFeatures(f types.Object, mode string, cloudProvider string) ([]qovery.ClusterRequestFeaturesInner, error) {
	if f.IsNull() || f.IsUnknown() || mode == "K3S" {
		return nil, nil
	}

	features := make([]qovery.ClusterRequestFeaturesInner, 0, len(f.Attributes()))
	if vpcSubnetAttr, ok := f.Attributes()[featureKeyVpcSubnet]; ok {
		vpcSubnet := vpcSubnetAttr.(types.String)
		// Normalize the legacy empty-string state value to the schema default so a provider
		// upgrade doesn't manufacture a features diff (and a forced redeploy).
		if !vpcSubnet.IsNull() && !vpcSubnet.IsUnknown() && vpcSubnet.ValueString() == "" {
			vpcSubnet = types.StringValue(clusterFeatureVpcSubnetDefault)
		}
		isCustom := !vpcSubnet.IsNull() && !vpcSubnet.IsUnknown() && vpcSubnet.ValueString() != clusterFeatureVpcSubnetDefault

		// q-core only takes a VPC subnet from an EKS cluster (AWS MANAGED): it rejects the
		// feature when it creates any other cluster, even with the default subnet, and ignores it
		// on edit. The default subnet is what every other cluster gets, so it is not sent there.
		switch {
		case cloudProvider == "AWS" && mode == string(qovery.KUBERNETESENUM_MANAGED):
			value := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
				String: ToStringPointer(vpcSubnet),
			})

			features = append(features, qovery.ClusterRequestFeaturesInner{
				Id:    new(featureIdVpcSubnet),
				Value: *value,
			})
		case isCustom && cloudProvider == "GCP":
			return nil, errors.New("features.vpc_subnet is not supported for GCP clusters")
		case isCustom:
			return nil, errors.New("features.vpc_subnet is only supported for AWS clusters whose kubernetes_mode is MANAGED")
		}
	}

	if gkeKmsKeyAttr, ok := f.Attributes()[featureKeyGkeKmsKey]; ok {
		gkeKmsKey := gkeKmsKeyAttr.(types.String)
		if !gkeKmsKey.IsNull() && !gkeKmsKey.IsUnknown() && gkeKmsKey.ValueString() != "" {
			value := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
				String: ToStringPointer(gkeKmsKey),
			})
			features = append(features, qovery.ClusterRequestFeaturesInner{
				Id:    new(featureIdGkeKmsKey),
				Value: *value,
			})
		}
	}

	staticIPAttr, hasStaticIP := f.Attributes()[featureKeyStaticIP]
	natGatewaysAttr, hasNatGateways := f.Attributes()[featureKeyNatGateways]
	staticIPEnabled := false
	if hasStaticIP {
		staticIPEnabled = ToBool(staticIPAttr.(types.Bool))
	}

	// Apply-time backstop: nat_gateways with enabled=true or count>1 is only valid for
	// GCP clusters with static_ip enabled. Plan-time validation (ValidateConfig) provides
	// the earlier user-facing error; this is a defensive safety net.
	if hasNatGateways && !natGatewaysAttr.IsNull() && !natGatewaysAttr.IsUnknown() {
		natGateways := natGatewaysAttr.(types.Object)
		natAttrs := natGateways.Attributes()
		blockEnabled := false
		if ev, ok := natAttrs["static_ips_enabled"]; ok && !ev.IsNull() && !ev.IsUnknown() {
			blockEnabled = ev.(types.Bool).ValueBool()
		}
		blockCount := int32(1)
		if cv, ok := natAttrs["static_ips_count"]; ok && !cv.IsNull() && !cv.IsUnknown() {
			blockCount = ToInt32(cv.(types.Int64))
		}
		if (blockEnabled || blockCount > 1) && (cloudProvider != "GCP" || !staticIPEnabled) {
			return nil, errors.New("features.nat_gateways with static_ips_enabled or static_ips_count > 1 requires a GCP cluster with features.static_ip enabled")
		}
	}

	if hasStaticIP {
		value := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
			Bool: ToBoolPointer(staticIPAttr.(types.Bool)),
		})

		features = append(features, qovery.ClusterRequestFeaturesInner{
			Id:    new(featureIdStaticIP),
			Value: *value,
		})

		if cloudProvider == "GCP" && staticIPEnabled {
			// GCP with static_ip=true: ALWAYS emit NAT_GATEWAY verbatim from the block
			// (including the disabled shape {false,1}) to keep DB params in sync with plan.
			blockEnabled := false
			blockCount := int32(1)
			if hasNatGateways && !natGatewaysAttr.IsNull() && !natGatewaysAttr.IsUnknown() {
				natGateways := natGatewaysAttr.(types.Object)
				natAttrs := natGateways.Attributes()
				if ev, ok := natAttrs["static_ips_enabled"]; ok && !ev.IsNull() && !ev.IsUnknown() {
					blockEnabled = ev.(types.Bool).ValueBool()
				}
				if cv, ok := natAttrs["static_ips_count"]; ok && !cv.IsNull() && !cv.IsUnknown() {
					blockCount = ToInt32(cv.(types.Int64))
				}
			}
			natGatewayType := qovery.ClusterFeatureNatGatewayTypeGcpAsClusterFeatureNatGatewayParametersNatGatewayType(
				qovery.NewClusterFeatureNatGatewayTypeGcp("gcp", blockEnabled, blockCount),
			)
			natGatewayParameters := qovery.ClusterFeatureNatGatewayParameters{}
			natGatewayParameters.SetNatGatewayType(natGatewayType)
			natValue := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
				ClusterFeatureNatGatewayParameters: &natGatewayParameters,
			})

			features = append(features, qovery.ClusterRequestFeaturesInner{
				Id:    new(featureIdNatGateway),
				Value: *natValue,
			})
		}
		// GCP && !staticIPEnabled: emit nothing (absent = not configured in q-core).
		// Non-GCP: never emit NAT_GATEWAY.
	}

	return appendRemainingQoveryClusterFeatures(features, f)
}

func appendRemainingQoveryClusterFeatures(features []qovery.ClusterRequestFeaturesInner, f types.Object) ([]qovery.ClusterRequestFeaturesInner, error) {
	if _, ok := f.Attributes()[featureKeyExistingVpc]; ok {
		v := f.Attributes()[featureKeyExistingVpc].(types.Object)
		if !v.IsNull() {
			feature := qovery.ClusterFeatureAwsExistingVpc{
				AwsVpcEksId:                        ToString(v.Attributes()["aws_vpc_eks_id"].(types.String)),
				EksSubnetsZoneAIds:                 ToStringArray(v.Attributes()["eks_subnets_zone_a_ids"].(types.List)),
				EksSubnetsZoneBIds:                 ToStringArray(v.Attributes()["eks_subnets_zone_b_ids"].(types.List)),
				EksSubnetsZoneCIds:                 ToStringArray(v.Attributes()["eks_subnets_zone_c_ids"].(types.List)),
				RdsSubnetsZoneAIds:                 ToStringArray(v.Attributes()["rds_subnets_zone_a_ids"].(types.List)),
				RdsSubnetsZoneBIds:                 ToStringArray(v.Attributes()["rds_subnets_zone_b_ids"].(types.List)),
				RdsSubnetsZoneCIds:                 ToStringArray(v.Attributes()["rds_subnets_zone_c_ids"].(types.List)),
				DocumentdbSubnetsZoneAIds:          ToStringArray(v.Attributes()["documentdb_subnets_zone_a_ids"].(types.List)),
				DocumentdbSubnetsZoneBIds:          ToStringArray(v.Attributes()["documentdb_subnets_zone_b_ids"].(types.List)),
				DocumentdbSubnetsZoneCIds:          ToStringArray(v.Attributes()["documentdb_subnets_zone_c_ids"].(types.List)),
				ElasticacheSubnetsZoneAIds:         ToStringArray(v.Attributes()["elasticache_subnets_zone_a_ids"].(types.List)),
				ElasticacheSubnetsZoneBIds:         ToStringArray(v.Attributes()["elasticache_subnets_zone_b_ids"].(types.List)),
				ElasticacheSubnetsZoneCIds:         ToStringArray(v.Attributes()["elasticache_subnets_zone_c_ids"].(types.List)),
				EksKarpenterFargateSubnetsZoneAIds: ToStringArray(v.Attributes()["eks_karpenter_fargate_subnets_zone_a_ids"].(types.List)),
				EksKarpenterFargateSubnetsZoneBIds: ToStringArray(v.Attributes()["eks_karpenter_fargate_subnets_zone_b_ids"].(types.List)),
				EksKarpenterFargateSubnetsZoneCIds: ToStringArray(v.Attributes()["eks_karpenter_fargate_subnets_zone_c_ids"].(types.List)),
				EksCreateNodesInPrivateSubnet:      ToBoolPointer(v.Attributes()["eks_create_nodes_in_private_subnet"].(types.Bool)),
			}
			value := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
				ClusterFeatureAwsExistingVpc: &feature,
			})

			features = append(features, qovery.ClusterRequestFeaturesInner{
				Id:    new(featureIdExistingVpc),
				Value: *value,
			})
		}
	}

	if _, ok := f.Attributes()[featureKeyGcpExistingVpc]; ok {
		v := f.Attributes()[featureKeyGcpExistingVpc].(types.Object)
		if !v.IsNull() {
			attrs := v.Attributes()
			feature := qovery.ClusterFeatureGcpExistingVpc{
				VpcName:                    ToString(attrs["vpc_name"].(types.String)),
				VpcProjectId:               ToNullableString(attrs["vpc_project_id"].(types.String)),
				SubnetworkName:             ToNullableString(attrs["subnetwork_name"].(types.String)),
				IpRangeServicesName:        ToNullableString(attrs["ip_range_services_name"].(types.String)),
				IpRangePodsName:            ToNullableString(attrs["ip_range_pods_name"].(types.String)),
				AdditionalIpRangePodsNames: ToStringArray(attrs["additional_ip_range_pods_names"].(types.List)),
				PrivateNodes:               ToBoolPointer(attrs["private_nodes"].(types.Bool)),
			}
			value := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
				ClusterFeatureGcpExistingVpc: &feature,
			})

			features = append(features, qovery.ClusterRequestFeaturesInner{
				Id:    new(featureIdExistingVpc),
				Value: *value,
			})
		}
	}

	if _, ok := f.Attributes()[featureKeyKarpenter]; ok {
		v := f.Attributes()[featureKeyKarpenter].(types.Object)
		if !v.IsNull() {
			defaultServiceArchitecture := v.Attributes()["default_service_architecture"].(types.String).ValueString()
			arch, err := toCpuArchitectureEnum(defaultServiceArchitecture)
			if err != nil {
				return nil, err
			}

			qoveryNodePools, err := toQoveryNodePools(v)
			if err != nil {
				return nil, err
			}

			// q-core rebuilds the Karpenter parameters from each request, so disk_iops and
			// disk_throughput are sent on every write: an omitted value clears the one set before.
			diskIops, _ := v.Attributes()["disk_iops"].(types.Int64)
			diskThroughput, _ := v.Attributes()["disk_throughput"].(types.Int64)

			// The API still requires the global spot flag, and it hands it to every node pool that
			// carries no spot_enabled of its own. toQoveryNodePools gives every pool an explicit
			// value, so the global decides nothing; it is sent as the OR of those values because
			// that is exactly what the API recomputes and stores, which keeps request and stored
			// state coherent.
			feature := qovery.ClusterFeatureKarpenterParameters{
				//nolint:staticcheck // SA1019: the API still requires the deprecated global flag
				SpotEnabled:                karpenterGlobalSpotEnabled(qoveryNodePools),
				DiskSizeInGib:              ToInt32(v.Attributes()["disk_size_in_gib"].(types.Int64)),
				DiskIops:                   ToInt32Pointer(diskIops),
				DiskThroughput:             ToInt32Pointer(diskThroughput),
				DefaultServiceArchitecture: arch,
				QoveryNodePools:            *qoveryNodePools,
			}
			value := qovery.NewNullableClusterRequestFeaturesInnerValue(&qovery.ClusterRequestFeaturesInnerValue{
				ClusterFeatureKarpenterParameters: &feature,
			})

			features = append(features, qovery.ClusterRequestFeaturesInner{
				Id:    new(featureIdKarpenter),
				Value: *value,
			})
		}
	}

	return features, nil
}

func toQoveryNodePools(obj types.Object) (*qovery.KarpenterNodePool, error) {
	karpenterNodePool := qovery.KarpenterNodePool{}

	qoveryNodePools, exists := obj.Attributes()["qovery_node_pools"].(basetypes.ObjectValue)
	if !exists {
		return nil, fmt.Errorf("qovery_node_pools field not found")
	}

	// Set requirements
	requirements, err := toQoveryNodePoolRequirements(qoveryNodePools.Attributes()["requirements"])
	if err != nil {
		return nil, err
	}
	karpenterNodePool.Requirements = requirements

	// Every node pool that exists gets an explicit spot_enabled: the stable and default pools
	// always exist, the cronjob pool only while its override is declared. The API hands its
	// global flag to any pool left without one, so leaving a pool out would let that flag,
	// rather than the configuration, decide where the pool runs.

	// Set stable node pool override
	stableOverride, err := extractStableNodePoolOverrideFromTypesObject(obj)
	if err != nil {
		return nil, err
	}
	karpenterNodePool.StableOverride = stableOverride

	// Set default node pool override
	defaultOverride, err := extractDefaultNodePoolOverrideFromTypesObject(obj)
	if err != nil {
		return nil, err
	}
	karpenterNodePool.DefaultOverride = defaultOverride

	// Set cronjob node pool override
	cronjobOverride, err := extractCronjobNodePoolOverrideFromTypesObject(obj)
	if err != nil {
		return nil, err
	}
	karpenterNodePool.CronjobOverride = cronjobOverride

	// Set GPU node pool override. Its spot_enabled is its own: the API never resolved it against
	// the global flag, and the global flag does not count it.
	gpuOverride, err := extractGpuNodePoolOverrideFromTypesObject(obj)
	if err != nil {
		return nil, err
	}
	karpenterNodePool.GpuOverride = gpuOverride

	return &karpenterNodePool, nil
}

// karpenterGlobalSpotEnabled returns the global spot flag to send alongside the node pools: the
// OR of their spot_enabled values, the cronjob pool counting only while its override is sent.
// This is the value the API recomputes and stores on every write.
func karpenterGlobalSpotEnabled(nodePools *qovery.KarpenterNodePool) bool {
	for _, spotEnabled := range []*bool{
		GetStableNodePoolSpotEnabled(nodePools.StableOverride),
		GetDefaultNodePoolSpotEnabled(nodePools.DefaultOverride),
		GetCronjobNodePoolSpotEnabled(nodePools.CronjobOverride),
	} {
		if spotEnabled != nil && *spotEnabled {
			return true
		}
	}
	return false
}

// extractNodePoolOverride returns the named node pool override object when the configuration
// declares it. A null or unknown block means the configuration does not declare it.
func extractNodePoolOverride(obj types.Object, name string) (basetypes.ObjectValue, bool, error) {
	qoveryNodePools, exists := obj.Attributes()["qovery_node_pools"].(basetypes.ObjectValue)
	if !exists {
		return basetypes.ObjectValue{}, false, fmt.Errorf("qovery_node_pools field not found")
	}

	overrideAttr, exists := qoveryNodePools.Attributes()[name]
	if !exists || overrideAttr == nil || overrideAttr.IsNull() || overrideAttr.IsUnknown() {
		return basetypes.ObjectValue{}, false, nil
	}

	override, ok := overrideAttr.(basetypes.ObjectValue)
	if !ok {
		return basetypes.ObjectValue{}, false, fmt.Errorf("%s field cannot be parsed to Object", name)
	}

	return override, true, nil
}

// extractNodePoolSpotEnabled returns the spot_enabled to send for a declared node pool override.
// The schema defaults the attribute to false, so an apply always sees a known value; null or
// unknown can only come from a plan that is not final yet and resolve to the same on-demand
// default.
func extractNodePoolSpotEnabled(override basetypes.ObjectValue) (bool, error) {
	spotEnabledAttr, exists := override.Attributes()["spot_enabled"]
	if !exists || spotEnabledAttr == nil || spotEnabledAttr.IsNull() || spotEnabledAttr.IsUnknown() {
		return false, nil
	}

	spotEnabled, ok := spotEnabledAttr.(basetypes.BoolValue)
	if !ok {
		return false, fmt.Errorf("spot_enabled field cannot be parsed to Bool")
	}

	return spotEnabled.ValueBool(), nil
}

// toQoveryNodePoolRequirements converts a requirements list, the one of qovery_node_pools or the
// one of gpu_override. Both must constrain the instance family, the instance size and the
// architecture.
func toQoveryNodePoolRequirements(requirementsAttr attr.Value) ([]qovery.KarpenterNodePoolRequirement, error) {
	requirementsList, ok := requirementsAttr.(basetypes.ListValue)
	if !ok {
		return nil, fmt.Errorf("requirements field is not a list")
	}

	requirements := make([]map[string]any, 0, len(requirementsList.Elements()))
	for _, reqAttr := range requirementsList.Elements() {
		reqMap, err := convertObjectToMap(reqAttr)
		if err != nil {
			return nil, fmt.Errorf("failed to extract requirements from types.Object: %v", err)
		}
		requirements = append(requirements, reqMap)
	}

	if len(requirements) == 0 {
		return nil, fmt.Errorf("karpenter nodepool requirements are mandatory: they must be set among [InstanceFamily, InstanceSize, Arch]")
	}

	// Check that requirements are correctly set
	distinctRequirementTypes := make(map[string]bool)
	for _, requirement := range requirements {
		key, ok := requirement["key"].(string)
		if !ok {
			return nil, fmt.Errorf("invalid key type for karpenter node pool requirement")
		}
		distinctRequirementTypes[key] = true
	}
	if len(distinctRequirementTypes) != 3 {
		return nil, fmt.Errorf("missing some karpenter nodepool requirement among [InstanceFamily, InstanceSize, Arch]")
	}

	qoveryRequirements := make([]qovery.KarpenterNodePoolRequirement, 0, len(requirements))
	for _, req := range requirements {
		key, ok := req["key"].(string)
		if !ok {
			return nil, fmt.Errorf("invalid key type")
		}

		var karpenterKey qovery.KarpenterNodePoolRequirementKey
		switch key {
		case "InstanceFamily":
			karpenterKey = qovery.KARPENTERNODEPOOLREQUIREMENTKEY_INSTANCE_FAMILY
		case "InstanceSize":
			karpenterKey = qovery.KARPENTERNODEPOOLREQUIREMENTKEY_INSTANCE_SIZE
		case "Arch":
			karpenterKey = qovery.KARPENTERNODEPOOLREQUIREMENTKEY_ARCH
		default:
			return nil, fmt.Errorf("unsupported key: %s", key)
		}

		operator, ok := req["operator"].(string)
		if !ok {
			return nil, fmt.Errorf("invalid operator type")
		}

		var karpenterOperator qovery.KarpenterNodePoolRequirementOperator
		switch operator {
		case "In":
			karpenterOperator = qovery.KARPENTERNODEPOOLREQUIREMENTOPERATOR_IN
		default:
			return nil, fmt.Errorf("unsupported operator: %s", operator)
		}

		values, ok := req["values"].([]string)
		if !ok {
			return nil, fmt.Errorf("invalid values type")
		}

		if len(values) == 0 {
			return nil, fmt.Errorf("karpenter node pool values must not be empty")
		}

		qoveryRequirements = append(qoveryRequirements, qovery.KarpenterNodePoolRequirement{
			Key:      karpenterKey,
			Operator: karpenterOperator,
			Values:   values,
		})
	}

	return qoveryRequirements, nil
}

// extractStableNodePoolOverrideFromTypesObject converts stable_override. The stable node pool
// always exists, so an override is returned even when the block is absent: it carries
// spot_enabled = false, the on-demand default.
func extractStableNodePoolOverrideFromTypesObject(obj types.Object) (*qovery.KarpenterStableNodePoolOverride, error) {
	qoveryStableOverride := qovery.KarpenterStableNodePoolOverride{}

	stableOverride, declared, err := extractNodePoolOverride(obj, "stable_override")
	if err != nil {
		return nil, err
	}
	if !declared {
		SetStableNodePoolSpotEnabled(&qoveryStableOverride, false)
		return &qoveryStableOverride, nil
	}

	// Set spot_enabled
	spotEnabled, err := extractNodePoolSpotEnabled(stableOverride)
	if err != nil {
		return nil, err
	}
	SetStableNodePoolSpotEnabled(&qoveryStableOverride, spotEnabled)

	// Set consolidation
	consolidation, err := toQoveryNodePoolConsolidation(stableOverride)
	if err != nil {
		return nil, err
	}
	qoveryStableOverride.Consolidation = consolidation

	// Set limits
	limits, err := toQoveryNodePoolLimits(stableOverride)
	if err != nil {
		return nil, err
	}
	qoveryStableOverride.Limits = limits

	qoveryStableOverride.ConsolidateAfter = toQoveryNodePoolConsolidateAfter(stableOverride)

	return &qoveryStableOverride, nil
}

// extractDefaultNodePoolOverrideFromTypesObject converts default_override. The default node pool
// always exists, so an override is returned even when the block is absent: it carries
// spot_enabled = false, the on-demand default.
func extractDefaultNodePoolOverrideFromTypesObject(obj types.Object) (*qovery.KarpenterDefaultNodePoolOverride, error) {
	qoveryDefaultOverride := qovery.KarpenterDefaultNodePoolOverride{}

	defaultOverride, declared, err := extractNodePoolOverride(obj, "default_override")
	if err != nil {
		return nil, err
	}
	if !declared {
		SetDefaultNodePoolSpotEnabled(&qoveryDefaultOverride, false)
		return &qoveryDefaultOverride, nil
	}

	// Set spot_enabled
	spotEnabled, err := extractNodePoolSpotEnabled(defaultOverride)
	if err != nil {
		return nil, err
	}
	SetDefaultNodePoolSpotEnabled(&qoveryDefaultOverride, spotEnabled)

	// Set limits
	limits, err := toQoveryNodePoolLimits(defaultOverride)
	if err != nil {
		return nil, err
	}
	qoveryDefaultOverride.Limits = limits

	qoveryDefaultOverride.ConsolidateAfter = toQoveryNodePoolConsolidateAfter(defaultOverride)

	return &qoveryDefaultOverride, nil
}

// extractCronjobNodePoolOverrideFromTypesObject converts the cronjob_override block. The block
// is never synthesized: its mere presence enables the dedicated cronjob node pool across the
// Qovery stack, so it is sent only when the configuration declares it, with an explicit
// spot_enabled like every other pool.
func extractCronjobNodePoolOverrideFromTypesObject(obj types.Object) (*qovery.KarpenterCronjobNodePoolOverride, error) {
	cronjobOverride, declared, err := extractNodePoolOverride(obj, "cronjob_override")
	if err != nil {
		return nil, err
	}
	if !declared {
		return nil, nil
	}

	qoveryCronjobOverride := qovery.KarpenterCronjobNodePoolOverride{}

	spotEnabled, err := extractNodePoolSpotEnabled(cronjobOverride)
	if err != nil {
		return nil, err
	}
	SetCronjobNodePoolSpotEnabled(&qoveryCronjobOverride, spotEnabled)

	consolidation, err := toQoveryNodePoolConsolidation(cronjobOverride)
	if err != nil {
		return nil, err
	}
	qoveryCronjobOverride.Consolidation = consolidation

	limits, err := toQoveryNodePoolLimits(cronjobOverride)
	if err != nil {
		return nil, err
	}
	qoveryCronjobOverride.Limits = limits

	qoveryCronjobOverride.ConsolidateAfter = toQoveryNodePoolConsolidateAfter(cronjobOverride)

	return &qoveryCronjobOverride, nil
}

// extractGpuNodePoolOverrideFromTypesObject converts the gpu_override block. Like
// cronjob_override, the block is never synthesized: q-core rebuilds the node pools from each
// request, so a request without it deletes the GPU node pool and one with it creates the pool.
// It is sent only when the configuration declares it, with every field explicit.
func extractGpuNodePoolOverrideFromTypesObject(obj types.Object) (*qovery.KarpenterGpuNodePoolOverride, error) {
	gpuOverride, declared, err := extractNodePoolOverride(obj, "gpu_override")
	if err != nil {
		return nil, err
	}
	if !declared {
		return nil, nil
	}

	requirements, err := toQoveryNodePoolRequirements(gpuOverride.Attributes()["requirements"])
	if err != nil {
		return nil, fmt.Errorf("gpu_override: %w", err)
	}

	spotEnabled, err := extractNodePoolSpotEnabled(gpuOverride)
	if err != nil {
		return nil, err
	}

	consolidation, err := toQoveryNodePoolConsolidation(gpuOverride)
	if err != nil {
		return nil, err
	}

	limits, err := toQoveryNodePoolLimits(gpuOverride)
	if err != nil {
		return nil, err
	}

	return &qovery.KarpenterGpuNodePoolOverride{
		Requirements:   requirements,
		DiskSizeInGib:  ToInt32Pointer(gpuOverride.Attributes()["disk_size_in_gib"].(basetypes.Int64Value)),
		DiskIops:       ToInt32Pointer(gpuOverride.Attributes()["disk_iops"].(basetypes.Int64Value)),
		DiskThroughput: ToInt32Pointer(gpuOverride.Attributes()["disk_throughput"].(basetypes.Int64Value)),
		SpotEnabled:    &spotEnabled,
		// Unlike the other fields, the API keeps the saved reservations when the field is absent:
		// a null set is sent as [] to clear them.
		CapacityReservationIds: ToStringArrayFromSet(gpuOverride.Attributes()["capacity_reservation_ids"].(basetypes.SetValue)),
		Consolidation:          consolidation,
		Limits:                 limits,
		ConsolidateAfter:       toQoveryNodePoolConsolidateAfter(gpuOverride),
	}, nil
}

// toQoveryNodePoolConsolidateAfter converts the consolidate_after of a node pool override. It is
// nil when the override does not set one: the node pool then uses the Qovery default. q-core
// rebuilds the node pools from each request, so leaving it out clears a value set before.
func toQoveryNodePoolConsolidateAfter(override basetypes.ObjectValue) *string {
	consolidateAfter, _ := override.Attributes()["consolidate_after"].(basetypes.StringValue)
	return ToStringPointer(consolidateAfter)
}

// toQoveryNodePoolConsolidation converts the consolidation of a node pool override. It is nil when
// the override does not set one: no consolidation happens then.
func toQoveryNodePoolConsolidation(override basetypes.ObjectValue) (*qovery.KarpenterNodePoolConsolidation, error) {
	consolidationAttr, hasConsolidation := override.Attributes()["consolidation"]
	if !hasConsolidation || consolidationAttr == nil || consolidationAttr.IsNull() {
		return nil, nil
	}

	consolidation, ok := consolidationAttr.(basetypes.ObjectValue)
	if !ok {
		return nil, fmt.Errorf("consolidation field cannot be parsed to Object")
	}

	consolidationEnabled := consolidation.Attributes()["enabled"].(basetypes.BoolValue)
	consolidationDays := consolidation.Attributes()["days"].(basetypes.ListValue)
	consolidationStartTime := consolidation.Attributes()["start_time"].(basetypes.StringValue)
	consolidationDuration := consolidation.Attributes()["duration"].(basetypes.StringValue)

	// Converts consolidation days (string) to expected enum type (WeekdayEnum)
	consolidationWeekDayEnumList := make([]qovery.WeekdayEnum, 0)
	for _, value := range consolidationDays.Elements() {
		valueAsString := value.(basetypes.StringValue).ValueString()
		fromValue, err := qovery.NewWeekdayEnumFromValue(valueAsString)
		if err != nil {
			return nil, fmt.Errorf("cannot convert '%s' to WeekdayEnum", valueAsString)
		}
		consolidationWeekDayEnumList = append(consolidationWeekDayEnumList, *fromValue)
	}

	return qovery.NewKarpenterNodePoolConsolidation(
		consolidationEnabled.ValueBool(),
		consolidationWeekDayEnumList,
		consolidationStartTime.ValueString(),
		consolidationDuration.ValueString(),
	), nil
}

// toQoveryNodePoolLimits converts the limits of a node pool override. It is nil when the override
// does not set any. Only the GPU node pool limits carry max_gpu; every other pool sends 0.
func toQoveryNodePoolLimits(override basetypes.ObjectValue) (*qovery.KarpenterNodePoolLimits, error) {
	limitsAttr, hasLimits := override.Attributes()["limits"]
	if !hasLimits || limitsAttr == nil || limitsAttr.IsNull() {
		return nil, nil
	}

	limits, ok := limitsAttr.(basetypes.ObjectValue)
	if !ok {
		return nil, fmt.Errorf("limits field cannot be parsed to Object")
	}

	enabled := limits.Attributes()["enabled"].(basetypes.BoolValue)
	limitsCpu := limits.Attributes()["max_cpu_in_vcpu"].(basetypes.Int64Value)
	limitsRam := limits.Attributes()["max_memory_in_gibibytes"].(basetypes.Int64Value)
	var limitsGpu int32
	if maxGpu, ok := limits.Attributes()["max_gpu"].(basetypes.Int64Value); ok {
		limitsGpu = ToInt32(maxGpu)
	}

	return qovery.NewKarpenterNodePoolLimits(enabled.ValueBool(), ToInt32(limitsCpu), ToInt32(limitsRam), limitsGpu), nil
}

func convertObjectToMap(obj attr.Value) (map[string]any, error) {
	reqObject, ok := obj.(basetypes.ObjectValue)
	if !ok {
		return nil, fmt.Errorf("requirement is not an object")
	}

	reqMap := make(map[string]any)

	for key, attr := range reqObject.Attributes() {
		switch v := attr.(type) {
		case basetypes.StringValue:
			reqMap[key] = v.ValueString()
		case basetypes.ListValue:
			values := make([]string, len(v.Elements()))
			for i, elem := range v.Elements() {
				if strVal, ok := elem.(basetypes.StringValue); ok {
					values[i] = strVal.ValueString()
				}
			}
			reqMap[key] = values
		default:
			return nil, fmt.Errorf("unsupported attribute type for key %s", key)
		}
	}

	return reqMap, nil
}

func toCpuArchitectureEnum(arch string) (qovery.CpuArchitectureEnum, error) {
	switch arch {
	case string(qovery.CPUARCHITECTUREENUM_AMD64), string(qovery.CPUARCHITECTUREENUM_ARM64):
		return qovery.CpuArchitectureEnum(arch), nil
	default:
		return "", fmt.Errorf("invalid CPU architecture: %s", arch)
	}
}

// The Karpenter node pool object shapes are used by the schema conversion, by the
// TF -> API extraction and by the API -> TF injection. They live in one place each so
// the three stay in sync.

func karpenterRequirementAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"key":      types.StringType,
		"operator": types.StringType,
		"values":   types.ListType{ElemType: types.StringType},
	}
}

func karpenterConsolidationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":    types.BoolType,
		"days":       types.ListType{ElemType: types.StringType},
		"start_time": types.StringType,
		"duration":   types.StringType,
	}
}

func karpenterLimitsAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":                 types.BoolType,
		"max_cpu_in_vcpu":         types.Int64Type,
		"max_memory_in_gibibytes": types.Int64Type,
	}
}

func karpenterStableOverrideAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"spot_enabled":      types.BoolType,
		"consolidation":     types.ObjectType{AttrTypes: karpenterConsolidationAttrTypes()},
		"limits":            types.ObjectType{AttrTypes: karpenterLimitsAttrTypes()},
		"consolidate_after": types.StringType,
	}
}

func karpenterDefaultOverrideAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"spot_enabled":      types.BoolType,
		"limits":            types.ObjectType{AttrTypes: karpenterLimitsAttrTypes()},
		"consolidate_after": types.StringType,
	}
}

func karpenterCronjobOverrideAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"spot_enabled":      types.BoolType,
		"consolidation":     types.ObjectType{AttrTypes: karpenterConsolidationAttrTypes()},
		"limits":            types.ObjectType{AttrTypes: karpenterLimitsAttrTypes()},
		"consolidate_after": types.StringType,
	}
}

// karpenterGpuLimitsAttrTypes is the limits shape of the GPU node pool: the shared one plus max_gpu.
func karpenterGpuLimitsAttrTypes() map[string]attr.Type {
	attrTypes := karpenterLimitsAttrTypes()
	attrTypes["max_gpu"] = types.Int64Type
	return attrTypes
}

func karpenterGpuOverrideAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"requirements":             types.ListType{ElemType: types.ObjectType{AttrTypes: karpenterRequirementAttrTypes()}},
		"disk_size_in_gib":         types.Int64Type,
		"disk_iops":                types.Int64Type,
		"disk_throughput":          types.Int64Type,
		"spot_enabled":             types.BoolType,
		"capacity_reservation_ids": types.SetType{ElemType: types.StringType},
		"consolidation":            types.ObjectType{AttrTypes: karpenterConsolidationAttrTypes()},
		"limits":                   types.ObjectType{AttrTypes: karpenterGpuLimitsAttrTypes()},
		"consolidate_after":        types.StringType,
	}
}

func karpenterNodePoolsAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"requirements":     types.ListType{ElemType: types.ObjectType{AttrTypes: karpenterRequirementAttrTypes()}},
		"stable_override":  types.ObjectType{AttrTypes: karpenterStableOverrideAttrTypes()},
		"default_override": types.ObjectType{AttrTypes: karpenterDefaultOverrideAttrTypes()},
		"cronjob_override": types.ObjectType{AttrTypes: karpenterCronjobOverrideAttrTypes()},
		"gpu_override":     types.ObjectType{AttrTypes: karpenterGpuOverrideAttrTypes()},
	}
}

func createKarpenterFeatureAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"disk_size_in_gib":             types.Int64Type,
		"disk_iops":                    types.Int64Type,
		"disk_throughput":              types.Int64Type,
		"default_service_architecture": types.StringType,
		"qovery_node_pools":            types.ObjectType{AttrTypes: karpenterNodePoolsAttrTypes()},
	}
}

// createFeaturesAttrTypes returns the attribute types for the features object
func createFeaturesAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		featureKeyVpcSubnet:      types.StringType,
		featureKeyStaticIP:       types.BoolType,
		featureKeyNatGateways:    types.ObjectType{AttrTypes: createNatGatewaysFeatureAttrTypes()},
		featureKeyExistingVpc:    types.ObjectType{AttrTypes: createExistingVpcFeatureAttrTypes()},
		featureKeyGcpExistingVpc: types.ObjectType{AttrTypes: createGcpExistingVpcFeatureAttrTypes()},
		featureKeyKarpenter:      types.ObjectType{AttrTypes: createKarpenterFeatureAttrTypes()},
		featureKeyGkeKmsKey:      types.StringType,
	}
}

func createNatGatewaysFeatureAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"static_ips_enabled": types.BoolType,
		"static_ips_count":   types.Int64Type,
	}
}

func createExistingVpcFeatureAttrTypes() map[string]attr.Type {
	attrTypes := make(map[string]attr.Type)
	attrTypes["aws_vpc_eks_id"] = types.StringType
	attrTypes["eks_subnets_zone_a_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["eks_subnets_zone_b_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["eks_subnets_zone_c_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["rds_subnets_zone_a_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["rds_subnets_zone_b_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["rds_subnets_zone_c_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["documentdb_subnets_zone_a_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["documentdb_subnets_zone_b_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["documentdb_subnets_zone_c_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["elasticache_subnets_zone_a_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["elasticache_subnets_zone_b_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["elasticache_subnets_zone_c_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["eks_karpenter_fargate_subnets_zone_a_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["eks_karpenter_fargate_subnets_zone_b_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["eks_karpenter_fargate_subnets_zone_c_ids"] = types.ListType{ElemType: types.StringType}
	attrTypes["eks_create_nodes_in_private_subnet"] = types.BoolType

	return attrTypes
}

// createGcpExistingVpcFeatureAttrTypes returns the attribute types for the GCP existing VPC feature.
func createGcpExistingVpcFeatureAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"vpc_name":                       types.StringType,
		"vpc_project_id":                 types.StringType,
		"subnetwork_name":                types.StringType,
		"ip_range_services_name":         types.StringType,
		"ip_range_pods_name":             types.StringType,
		"additional_ip_range_pods_names": types.ListType{ElemType: types.StringType},
		"private_nodes":                  types.BoolType,
	}
}

// karpenterPlanView exposes the parts of the plan — or, on a refresh, of the prior state —
// that the API -> Terraform conversion needs to stay plan-consistent. It is unavailable on an
// import or a data source read, where there is no plan to be consistent with; the conversion
// then falls back to what the API response actually contains.
type karpenterPlanView struct {
	available bool
	karpenter basetypes.ObjectValue
}

func newKarpenterPlanView(planKarpenter types.Object) karpenterPlanView {
	if planKarpenter.IsNull() || planKarpenter.IsUnknown() {
		return karpenterPlanView{}
	}
	return karpenterPlanView{available: true, karpenter: planKarpenter}
}

// override returns the planned node pool override block and whether the plan declares it.
func (p karpenterPlanView) override(name string) (basetypes.ObjectValue, bool) {
	if !p.available {
		return basetypes.ObjectValue{}, false
	}
	nodePools, ok := p.karpenter.Attributes()["qovery_node_pools"].(basetypes.ObjectValue)
	if !ok || nodePools.IsNull() || nodePools.IsUnknown() {
		return basetypes.ObjectValue{}, false
	}
	override, ok := nodePools.Attributes()[name].(basetypes.ObjectValue)
	if !ok || override.IsNull() || override.IsUnknown() {
		return basetypes.ObjectValue{}, false
	}
	return override, true
}

// declaresOverride reports whether the plan contains the named node pool override block.
func (p karpenterPlanView) declaresOverride(name string) bool {
	_, ok := p.override(name)
	return ok
}

// overrideKnownAbsent reports whether the named node pool override block is known to be absent.
// An override, or a qovery_node_pools object, that is still unknown at plan time may resolve to a
// block, so it is not reported as absent.
func (p karpenterPlanView) overrideKnownAbsent(name string) bool {
	if !p.available {
		return false
	}
	nodePools, ok := p.karpenter.Attributes()["qovery_node_pools"].(basetypes.ObjectValue)
	if !ok || nodePools.IsUnknown() {
		return false
	}
	if nodePools.IsNull() {
		return true
	}
	override, ok := nodePools.Attributes()[name].(basetypes.ObjectValue)
	return !ok || override.IsNull()
}

// requirements returns the requirements of qovery_node_pools, or of the named node pool override
// when override is not empty. The list is null when this view does not hold them.
func (p karpenterPlanView) requirements(override string) types.List {
	nullList := types.ListNull(types.ObjectType{AttrTypes: karpenterRequirementAttrTypes()})
	if !p.available {
		return nullList
	}
	nodePools, ok := p.karpenter.Attributes()["qovery_node_pools"].(basetypes.ObjectValue)
	if !ok || nodePools.IsNull() || nodePools.IsUnknown() {
		return nullList
	}
	holder := nodePools
	if override != "" {
		if holder, ok = p.override(override); !ok {
			return nullList
		}
	}
	requirements, ok := holder.Attributes()["requirements"].(basetypes.ListValue)
	if !ok {
		return nullList
	}
	return requirements
}

// gpuCapacityReservationIDs returns the capacity_reservation_ids of the planned gpu_override. The
// set is null when this view does not hold the block.
func (p karpenterPlanView) gpuCapacityReservationIDs() types.Set {
	override, ok := p.override("gpu_override")
	if !ok {
		return types.SetNull(types.StringType)
	}
	ids, ok := override.Attributes()["capacity_reservation_ids"].(basetypes.SetValue)
	if !ok {
		return types.SetNull(types.StringType)
	}
	return ids
}

// karpenterNodePoolOverrideNames lists the node pool overrides that carry a spot_enabled, in a
// fixed order.
var karpenterNodePoolOverrideNames = []string{"stable_override", "default_override", "cronjob_override", "gpu_override"}

// spotEnabled reports whether the named node pool runs on spot instances according to this
// karpenter object, and whether that is known. A known-absent override means on-demand: the
// schema defaults spot_enabled to false, and the read path stores every undeclared stable or
// default pool that runs on spot. An override, or a qovery_node_pools object, that is still
// unknown at plan time may resolve to anything, so it is reported as unknown rather than as
// on-demand.
func (p karpenterPlanView) spotEnabled(name string) (enabled bool, known bool) {
	if !p.available {
		return false, false
	}
	nodePools, ok := p.karpenter.Attributes()["qovery_node_pools"].(basetypes.ObjectValue)
	if !ok || nodePools.IsNull() {
		return false, true
	}
	if nodePools.IsUnknown() {
		return false, false
	}
	override, ok := nodePools.Attributes()[name].(basetypes.ObjectValue)
	if !ok || override.IsNull() {
		return false, true
	}
	if override.IsUnknown() {
		return false, false
	}
	spotEnabled, ok := override.Attributes()["spot_enabled"].(basetypes.BoolValue)
	if !ok || spotEnabled.IsUnknown() {
		return false, false
	}
	return spotEnabled.ValueBool(), true
}

// effectiveNodePoolSpotEnabled resolves where a node pool runs from an API response. The API
// omits a per node pool spot_enabled equal to the global flag it derived, so an absent value
// means the global one; the omission is lossless.
func effectiveNodePoolSpotEnabled(apiValue *bool, globalSpotEnabled bool) bool {
	if apiValue != nil {
		return *apiValue
	}
	return globalSpotEnabled
}

// storeNodePoolOverride decides whether a stable or default override reaches the state. Both node
// pools always exist, so the question is only whether the block says anything the schema default
// would not:
//   - a declared block is always stored, so the configuration and the state line up;
//   - consolidation, limits or consolidate_after are real content;
//   - a pool running on spot differs from the on-demand default. Storing it makes the plan show
//     the block's removal, i.e. the switch back to on-demand, instead of the next apply performing
//     it silently. This is how a configuration upgraded from 0.x without pinning its spot pools
//     gets to see them.
//
// An undeclared on-demand pool with nothing else carries no information and stays out of state,
// so a configuration that never declares the blocks plans clean. The rule is the same with and
// without a plan, which keeps import and apply in agreement for such configurations.
//
// The data source has no plan to line up with and no diff to keep quiet, so it reports both pools
// unconditionally, with where they run.
func storeNodePoolOverride(plan karpenterPlanView, name string, mode clusterReadMode, hasContent, spotEnabled bool) bool {
	return mode == clusterReadModeDataSource || plan.declaresOverride(name) || hasContent || spotEnabled
}

func karpenterConsolidationAttrValue(consolidation *qovery.KarpenterNodePoolConsolidation) basetypes.ObjectValue {
	if consolidation == nil {
		return types.ObjectNull(karpenterConsolidationAttrTypes())
	}

	days := make([]attr.Value, len(consolidation.Days))
	for i, day := range consolidation.Days {
		days[i] = types.StringValue(string(day))
	}

	return types.ObjectValueMust(karpenterConsolidationAttrTypes(), map[string]attr.Value{
		"enabled":    types.BoolValue(consolidation.Enabled),
		"days":       types.ListValueMust(types.StringType, days),
		"start_time": types.StringValue(consolidation.StartTime),
		"duration":   types.StringValue(consolidation.Duration),
	})
}

func karpenterLimitsAttrValue(limits *qovery.KarpenterNodePoolLimits) basetypes.ObjectValue {
	if limits == nil {
		return types.ObjectNull(karpenterLimitsAttrTypes())
	}

	return types.ObjectValueMust(karpenterLimitsAttrTypes(), map[string]attr.Value{
		"enabled":                 types.BoolValue(limits.Enabled),
		"max_cpu_in_vcpu":         types.Int64Value(int64(limits.MaxCpuInVcpu)),
		"max_memory_in_gibibytes": types.Int64Value(int64(limits.MaxMemoryInGibibytes)),
	})
}

func karpenterGpuLimitsAttrValue(limits *qovery.KarpenterNodePoolLimits) basetypes.ObjectValue {
	if limits == nil {
		return types.ObjectNull(karpenterGpuLimitsAttrTypes())
	}

	return types.ObjectValueMust(karpenterGpuLimitsAttrTypes(), map[string]attr.Value{
		"enabled":                 types.BoolValue(limits.Enabled),
		"max_cpu_in_vcpu":         types.Int64Value(int64(limits.MaxCpuInVcpu)),
		"max_memory_in_gibibytes": types.Int64Value(int64(limits.MaxMemoryInGibibytes)),
		"max_gpu":                 types.Int64Value(int64(limits.MaxGpu)),
	})
}

// karpenterRequirementsAttrValue converts the requirements of an API response. prior is the
// planned list on apply and the state on refresh, or null without a plan (import, data source).
//
// Karpenter matches a requirement against any of its values, so neither the order of the
// requirements nor the order or repetition of their values means anything. The Console rewrites
// both when its instance filter edits them: it lists the requirements as InstanceSize,
// InstanceFamily and Arch, and their values in the order of its instance type catalog, without
// duplicates. Where the API differs from prior only in these ways, prior's order and values are
// kept: the API form would otherwise show in the plan as a change that changes nothing. An added
// or removed requirement or value follows the API, so it shows in the plan, and so do the values
// of a key and operator that more than one requirement holds, which cannot be matched.
func karpenterRequirementsAttrValue(requirements []qovery.KarpenterNodePoolRequirement, prior types.List) basetypes.ListValue {
	priorRequirements := karpenterRequirementsFromList(prior)
	priorValues := make(map[string][]string, len(priorRequirements))
	priorCount := make(map[string]int, len(priorRequirements))
	for _, p := range priorRequirements {
		priorValues[p.id] = p.values
		priorCount[p.id]++
	}
	apiCount := make(map[string]int, len(requirements))
	for _, req := range requirements {
		apiCount[karpenterRequirementID(string(req.Key), string(req.Operator))]++
	}

	requirements = karpenterRequirementsInPriorOrder(requirements, priorRequirements)
	requirementsAttrList := make([]attr.Value, len(requirements))
	for i, req := range requirements {
		values := req.Values
		id := karpenterRequirementID(string(req.Key), string(req.Operator))
		if planned := priorValues[id]; planned != nil && priorCount[id] == 1 && apiCount[id] == 1 && sameStringSet(planned, values) {
			values = planned
		}
		valuesAttrList := make([]attr.Value, len(values))
		for j, val := range values {
			valuesAttrList[j] = types.StringValue(val)
		}

		requirementsAttrList[i] = types.ObjectValueMust(karpenterRequirementAttrTypes(), map[string]attr.Value{
			"key":      types.StringValue(string(req.Key)),
			"operator": types.StringValue(string(req.Operator)),
			"values":   types.ListValueMust(types.StringType, valuesAttrList),
		})
	}

	return types.ListValueMust(types.ObjectType{AttrTypes: karpenterRequirementAttrTypes()}, requirementsAttrList)
}

// karpenterPriorRequirement is a requirement of a plan or a state. values is nil when they are not
// all known.
type karpenterPriorRequirement struct {
	id     string
	values []string
}

// karpenterRequirementID identifies a requirement by its key and operator.
func karpenterRequirementID(key, operator string) string {
	return key + " " + operator
}

// karpenterRequirementsFromList reads a requirements list of a plan or a state. A null or unknown
// list reads as none, and a requirement whose key or operator is not known is skipped.
func karpenterRequirementsFromList(requirements types.List) []karpenterPriorRequirement {
	if requirements.IsNull() || requirements.IsUnknown() {
		return nil
	}
	priorRequirements := make([]karpenterPriorRequirement, 0, len(requirements.Elements()))
	for _, element := range requirements.Elements() {
		requirement, ok := element.(basetypes.ObjectValue)
		if !ok || requirement.IsNull() || requirement.IsUnknown() {
			continue
		}
		attrs := requirement.Attributes()
		key, keyOk := attrs["key"].(basetypes.StringValue)
		operator, operatorOk := attrs["operator"].(basetypes.StringValue)
		if !keyOk || !operatorOk || key.IsUnknown() || operator.IsUnknown() {
			continue
		}
		priorRequirements = append(priorRequirements, karpenterPriorRequirement{
			id:     karpenterRequirementID(key.ValueString(), operator.ValueString()),
			values: knownStrings(attrs["values"]),
		})
	}
	return priorRequirements
}

// knownStrings returns the elements of a list of strings, or nil when the list or one of its
// elements is not known.
func knownStrings(value attr.Value) []string {
	list, ok := value.(basetypes.ListValue)
	if !ok || list.IsNull() || list.IsUnknown() {
		return nil
	}
	values := make([]string, 0, len(list.Elements()))
	for _, element := range list.Elements() {
		v, ok := element.(basetypes.StringValue)
		if !ok || v.IsNull() || v.IsUnknown() {
			return nil
		}
		values = append(values, v.ValueString())
	}
	return values
}

// karpenterRequirementsInPriorOrder returns the API requirements in the order of prior when both
// hold the same requirements, each once, in another order. Otherwise it returns them in the API
// order.
func karpenterRequirementsInPriorOrder(requirements []qovery.KarpenterNodePoolRequirement, prior []karpenterPriorRequirement) []qovery.KarpenterNodePoolRequirement {
	if len(prior) != len(requirements) {
		return requirements
	}
	byID := make(map[string]qovery.KarpenterNodePoolRequirement, len(requirements))
	for _, req := range requirements {
		byID[karpenterRequirementID(string(req.Key), string(req.Operator))] = req
	}
	if len(byID) != len(requirements) {
		return requirements
	}

	ordered := make([]qovery.KarpenterNodePoolRequirement, 0, len(requirements))
	for _, p := range prior {
		req, ok := byID[p.id]
		if !ok {
			return requirements
		}
		delete(byID, p.id)
		ordered = append(ordered, req)
	}
	return ordered
}

// sameStringSet reports whether a and b hold the same strings, ignoring order and repetition.
func sameStringSet(a, b []string) bool {
	setA := make(map[string]struct{}, len(a))
	for _, v := range a {
		setA[v] = struct{}{}
	}
	setB := make(map[string]struct{}, len(b))
	for _, v := range b {
		setB[v] = struct{}{}
	}
	if len(setA) != len(setB) {
		return false
	}
	for v := range setA {
		if _, ok := setB[v]; !ok {
			return false
		}
	}
	return true
}

// karpenterGpuOverrideAttrValue converts the GPU node pool of an API response. The response
// carries its spot_enabled explicitly: the API only omits the per node pool values that the
// global flag stands for, and the global flag never covered the GPU node pool. priorRequirements
// is the planned or prior state requirements of the pool, see karpenterRequirementsAttrValue;
// priorCapacityReservationIDs decides whether no reservation is stored as null or [], see
// stringSetFromAPI.
func karpenterGpuOverrideAttrValue(gpuOverride *qovery.KarpenterGpuNodePoolOverride, priorRequirements types.List, priorCapacityReservationIDs types.Set) basetypes.ObjectValue {
	if gpuOverride == nil {
		return types.ObjectNull(karpenterGpuOverrideAttrTypes())
	}

	return types.ObjectValueMust(karpenterGpuOverrideAttrTypes(), map[string]attr.Value{
		"requirements":             karpenterRequirementsAttrValue(gpuOverride.Requirements, priorRequirements),
		"disk_size_in_gib":         FromInt32Pointer(gpuOverride.DiskSizeInGib),
		"disk_iops":                FromInt32Pointer(gpuOverride.DiskIops),
		"disk_throughput":          FromInt32Pointer(gpuOverride.DiskThroughput),
		"spot_enabled":             types.BoolValue(gpuOverride.GetSpotEnabled()),
		"capacity_reservation_ids": stringSetFromAPI(priorCapacityReservationIDs, gpuOverride.CapacityReservationIds),
		"consolidation":            karpenterConsolidationAttrValue(gpuOverride.Consolidation),
		"limits":                   karpenterGpuLimitsAttrValue(gpuOverride.Limits),
		"consolidate_after":        FromStringPointer(gpuOverride.ConsolidateAfter),
	})
}

func karpenterFeatureAttrValue(karpenterParameters *qovery.ClusterFeatureKarpenterParameters, planKarpenter types.Object, mode clusterReadMode) map[string]attr.Value {
	attrVals := make(map[string]attr.Value)
	var diags diag.Diagnostics

	if karpenterParameters == nil {
		return attrVals
	}

	plan := newKarpenterPlanView(planKarpenter)

	// The global spot flag is gone from the schema, but the response still needs it: the API omits
	// every per node pool spot_enabled equal to it, so it is what an omitted value resolves to.
	//nolint:staticcheck // SA1019: the deprecated global flag is how omitted per node pool values resolve
	globalSpotEnabled := karpenterParameters.SpotEnabled

	attrVals["disk_size_in_gib"] = FromInt32(karpenterParameters.DiskSizeInGib)
	attrVals["disk_iops"] = FromInt32Pointer(karpenterParameters.DiskIops)
	attrVals["disk_throughput"] = FromInt32Pointer(karpenterParameters.DiskThroughput)
	attrVals["default_service_architecture"] = FromString(string(karpenterParameters.DefaultServiceArchitecture))

	// Inject requirements
	nodePools := karpenterParameters.QoveryNodePools
	qoveryNodePoolsAttrVals := make(map[string]attr.Value)
	qoveryNodePoolsAttrVals["requirements"] = karpenterRequirementsAttrValue(nodePools.Requirements, plan.requirements(""))

	// Inject stable_override — see storeNodePoolOverride for when it is stored.
	stableOverride := nodePools.StableOverride
	var stableConsolidation *qovery.KarpenterNodePoolConsolidation
	var stableLimits *qovery.KarpenterNodePoolLimits
	var stableConsolidateAfter *string
	if stableOverride != nil {
		stableConsolidation = stableOverride.Consolidation
		stableLimits = stableOverride.Limits
		stableConsolidateAfter = stableOverride.ConsolidateAfter
	}
	stableSpotEnabled := effectiveNodePoolSpotEnabled(GetStableNodePoolSpotEnabled(stableOverride), globalSpotEnabled)
	stableHasContent := stableConsolidation != nil || stableLimits != nil || stableConsolidateAfter != nil
	if storeNodePoolOverride(plan, "stable_override", mode, stableHasContent, stableSpotEnabled) {
		qoveryNodePoolsAttrVals["stable_override"] = types.ObjectValueMust(karpenterStableOverrideAttrTypes(), map[string]attr.Value{
			"spot_enabled":      types.BoolValue(stableSpotEnabled),
			"consolidation":     karpenterConsolidationAttrValue(stableConsolidation),
			"limits":            karpenterLimitsAttrValue(stableLimits),
			"consolidate_after": FromStringPointer(stableConsolidateAfter),
		})
	} else {
		qoveryNodePoolsAttrVals["stable_override"] = types.ObjectNull(karpenterStableOverrideAttrTypes())
	}

	// Inject default_override — same rule as stable_override.
	defaultOverride := nodePools.DefaultOverride
	var defaultLimits *qovery.KarpenterNodePoolLimits
	var defaultConsolidateAfter *string
	if defaultOverride != nil {
		defaultLimits = defaultOverride.Limits
		defaultConsolidateAfter = defaultOverride.ConsolidateAfter
	}
	defaultSpotEnabled := effectiveNodePoolSpotEnabled(GetDefaultNodePoolSpotEnabled(defaultOverride), globalSpotEnabled)
	if storeNodePoolOverride(plan, "default_override", mode, defaultLimits != nil || defaultConsolidateAfter != nil, defaultSpotEnabled) {
		qoveryNodePoolsAttrVals["default_override"] = types.ObjectValueMust(karpenterDefaultOverrideAttrTypes(), map[string]attr.Value{
			"spot_enabled":      types.BoolValue(defaultSpotEnabled),
			"limits":            karpenterLimitsAttrValue(defaultLimits),
			"consolidate_after": FromStringPointer(defaultConsolidateAfter),
		})
	} else {
		qoveryNodePoolsAttrVals["default_override"] = types.ObjectNull(karpenterDefaultOverrideAttrTypes())
	}

	// Inject cronjob_override.
	// The presence of this block is what enables the dedicated cronjob node pool, and q-core
	// returns it only while the pool is enabled: neither its write path nor the per node pool
	// backfill ever creates one. The block is therefore stored exactly when the API returns it,
	// whatever the plan says. A pool enabled from the Console then shows in the plan as the block
	// being removed, and a pool disabled from the Console as the block being added back, instead
	// of the next apply reverting either change silently. After an apply the two agree anyway:
	// the request carries the block exactly when the configuration declares it.
	cronjobOverride := nodePools.CronjobOverride
	if cronjobOverride != nil {
		qoveryNodePoolsAttrVals["cronjob_override"] = types.ObjectValueMust(karpenterCronjobOverrideAttrTypes(), map[string]attr.Value{
			"spot_enabled":      types.BoolValue(effectiveNodePoolSpotEnabled(GetCronjobNodePoolSpotEnabled(cronjobOverride), globalSpotEnabled)),
			"consolidation":     karpenterConsolidationAttrValue(cronjobOverride.Consolidation),
			"limits":            karpenterLimitsAttrValue(cronjobOverride.Limits),
			"consolidate_after": FromStringPointer(cronjobOverride.ConsolidateAfter),
		})
	} else {
		qoveryNodePoolsAttrVals["cronjob_override"] = types.ObjectNull(karpenterCronjobOverrideAttrTypes())
	}

	// Inject gpu_override — same rule as cronjob_override. q-core rebuilds the node pools from each
	// request, so an apply whose request lacks the block deletes the GPU node pool. Storing the
	// block whenever the API returns it makes a pool created from the Console show in the plan as
	// the block being removed, instead of the next apply deleting it silently.
	priorCapacityReservationIDs := plan.gpuCapacityReservationIDs()
	if mode == clusterReadModeDataSource {
		priorCapacityReservationIDs = emptyStringSet()
	}
	qoveryNodePoolsAttrVals["gpu_override"] = karpenterGpuOverrideAttrValue(nodePools.GpuOverride, plan.requirements("gpu_override"), priorCapacityReservationIDs)

	// Inject qovery_node_pools
	attrVals["qovery_node_pools"], diags = types.ObjectValue(karpenterNodePoolsAttrTypes(), qoveryNodePoolsAttrVals)
	if diags.HasError() {
		return nil
	}

	return attrVals
}

// Infrastructure Charts Parameters helper functions

// validateIPAddressPool validates IP address pool format (single IP or IP-IP range)
func validateIPAddressPool(pool string) error {
	pool = strings.TrimSpace(pool)
	if pool == "" {
		return fmt.Errorf("IP address pool cannot be empty")
	}

	// Check if it's a range (IP-IP format)
	if strings.Contains(pool, "-") {
		parts := strings.Split(pool, "-")
		if len(parts) != 2 {
			return fmt.Errorf("invalid IP range format '%s': expected 'IP-IP'", pool)
		}
		startIP := net.ParseIP(strings.TrimSpace(parts[0]))
		endIP := net.ParseIP(strings.TrimSpace(parts[1]))
		if startIP == nil {
			return fmt.Errorf("invalid start IP in range '%s'", pool)
		}
		if endIP == nil {
			return fmt.Errorf("invalid end IP in range '%s'", pool)
		}
		// Ensure both are IPv4
		if startIP.To4() == nil {
			return fmt.Errorf("start IP '%s' is not a valid IPv4 address", parts[0])
		}
		if endIP.To4() == nil {
			return fmt.Errorf("end IP '%s' is not a valid IPv4 address", parts[1])
		}
	} else {
		// Single IP
		ip := net.ParseIP(pool)
		if ip == nil {
			return fmt.Errorf("invalid IP address '%s'", pool)
		}
		if ip.To4() == nil {
			return fmt.Errorf("IP '%s' is not a valid IPv4 address", pool)
		}
	}
	return nil
}

// createInfrastructureChartsParametersAttrTypes returns the attribute types for infrastructure charts parameters
func createInfrastructureChartsParametersAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		infraChartsNginxKey: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"replica_count":                             types.Int64Type,
				"default_ssl_certificate":                   types.StringType,
				"publish_status_address":                    types.StringType,
				"annotation_metal_lb_load_balancer_ips":     types.StringType,
				"annotation_external_dns_kubernetes_target": types.StringType,
			},
		},
		infraChartsCertManagerKey: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"kubernetes_namespace": types.StringType,
			},
		},
		infraChartsMetalLbKey: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"ip_address_pools": types.ListType{ElemType: types.StringType},
			},
		},
		infraChartsEksAnywhereKey: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"yaml_file_path": types.StringType,
				"git_repository": types.ObjectType{
					AttrTypes: map[string]attr.Type{
						"url":          types.StringType,
						"git_token_id": types.StringType,
						"commit_id":    types.StringType,
						"branch":       types.StringType,
						"provider":     types.StringType,
					},
				},
				infraChartsClusterBackupKey: types.ObjectType{
					AttrTypes: map[string]attr.Type{
						"enabled": types.BoolType,
						"s3": types.ObjectType{
							AttrTypes: map[string]attr.Type{
								"bucket":     types.StringType,
								"region":     types.StringType,
								"role_arn":   types.StringType,
								"key_prefix": types.StringType,
							},
						},
					},
				},
			},
		},
	}
}

// toQoveryInfrastructureChartsParameters converts Terraform infrastructure charts parameters to Qovery API format
func toQoveryInfrastructureChartsParameters(obj types.Object) (*qovery.ClusterInfrastructureChartsParameters, error) {
	if obj.IsNull() || obj.IsUnknown() {
		return nil, nil
	}

	params := qovery.NewClusterInfrastructureChartsParameters()

	// Parse nginx parameters
	if nginxAttr, ok := obj.Attributes()[infraChartsNginxKey]; ok && !nginxAttr.IsNull() {
		nginxObj := nginxAttr.(types.Object)
		nginxParams := qovery.NewClusterInfrastructureNginxChartParameters()

		if v, ok := nginxObj.Attributes()["replica_count"]; ok && !v.IsNull() && !v.IsUnknown() {
			val := int32(v.(types.Int64).ValueInt64())
			nginxParams.ReplicaCount = &val
		}
		if v, ok := nginxObj.Attributes()["default_ssl_certificate"]; ok && !v.IsNull() && !v.IsUnknown() {
			val := v.(types.String).ValueString()
			nginxParams.DefaultSslCertificate = &val
		}
		if v, ok := nginxObj.Attributes()["publish_status_address"]; ok && !v.IsNull() && !v.IsUnknown() {
			val := v.(types.String).ValueString()
			nginxParams.PublishStatusAddress = &val
		}
		if v, ok := nginxObj.Attributes()["annotation_metal_lb_load_balancer_ips"]; ok && !v.IsNull() && !v.IsUnknown() {
			val := v.(types.String).ValueString()
			nginxParams.AnnotationMetalLbLoadBalancerIps = &val
		}
		if v, ok := nginxObj.Attributes()["annotation_external_dns_kubernetes_target"]; ok && !v.IsNull() && !v.IsUnknown() {
			val := v.(types.String).ValueString()
			nginxParams.AnnotationExternalDnsKubernetesTarget = &val
		}
		params.NginxParameters = nginxParams
	}

	// Parse cert manager parameters
	if certManagerAttr, ok := obj.Attributes()[infraChartsCertManagerKey]; ok && !certManagerAttr.IsNull() {
		certManagerObj := certManagerAttr.(types.Object)
		certManagerParams := qovery.NewClusterInfrastructureCertManagerChartParameters()

		if v, ok := certManagerObj.Attributes()["kubernetes_namespace"]; ok && !v.IsNull() && !v.IsUnknown() {
			val := v.(types.String).ValueString()
			certManagerParams.KubernetesNamespace = &val
		}
		params.CertManagerParameters = certManagerParams
	}

	// Parse metal LB parameters
	if metalLbAttr, ok := obj.Attributes()[infraChartsMetalLbKey]; ok && !metalLbAttr.IsNull() {
		metalLbObj := metalLbAttr.(types.Object)
		metalLbParams := qovery.NewClusterInfrastructureMetalLbChartParameters()

		if v, ok := metalLbObj.Attributes()["ip_address_pools"]; ok && !v.IsNull() && !v.IsUnknown() {
			poolsList := v.(types.List)
			pools := make([]string, 0, len(poolsList.Elements()))
			for _, elem := range poolsList.Elements() {
				pool := elem.(types.String).ValueString()
				// Validate IP pool format
				if err := validateIPAddressPool(pool); err != nil {
					return nil, fmt.Errorf("invalid ip_address_pools: %w", err)
				}
				pools = append(pools, pool)
			}
			metalLbParams.IpAddressPools = pools
		}
		params.MetalLbParameters = metalLbParams
	}

	// Parse EKS Anywhere parameters
	if eksAnywhereAttr, ok := obj.Attributes()[infraChartsEksAnywhereKey]; ok && !eksAnywhereAttr.IsNull() {
		eksAnywhereObj := eksAnywhereAttr.(types.Object)
		eksAnywhereAttrs := eksAnywhereObj.Attributes()

		yamlFilePathAttr, ok := eksAnywhereAttrs["yaml_file_path"]
		if !ok || yamlFilePathAttr.IsNull() || yamlFilePathAttr.IsUnknown() {
			return nil, fmt.Errorf("eks_anywhere_parameters.yaml_file_path is required")
		}
		yamlFilePath := yamlFilePathAttr.(types.String).ValueString()

		gitRepositoryAttr, ok := eksAnywhereAttrs["git_repository"]
		if !ok || gitRepositoryAttr.IsNull() || gitRepositoryAttr.IsUnknown() {
			return nil, fmt.Errorf("eks_anywhere_parameters.git_repository is required")
		}
		gitRepositoryObj := gitRepositoryAttr.(types.Object)
		gitRepositoryAttrs := gitRepositoryObj.Attributes()

		urlAttr, ok := gitRepositoryAttrs["url"]
		if !ok || urlAttr.IsNull() || urlAttr.IsUnknown() {
			return nil, fmt.Errorf("eks_anywhere_parameters.git_repository.url is required")
		}
		url := urlAttr.(types.String).ValueString()

		gitTokenIDAttr, ok := gitRepositoryAttrs["git_token_id"]
		if !ok || gitTokenIDAttr.IsNull() || gitTokenIDAttr.IsUnknown() {
			return nil, fmt.Errorf("eks_anywhere_parameters.git_repository.git_token_id is required")
		}
		gitTokenID := gitTokenIDAttr.(types.String).ValueString()

		gitRepository := qovery.NewClusterEksAnywhereGitRepository(url, gitTokenID)

		if commitIDAttr, ok := gitRepositoryAttrs["commit_id"]; ok && !commitIDAttr.IsNull() && !commitIDAttr.IsUnknown() {
			commitID := commitIDAttr.(types.String).ValueString()
			gitRepository.CommitId = &commitID
		}

		if branchAttr, ok := gitRepositoryAttrs["branch"]; ok && !branchAttr.IsNull() && !branchAttr.IsUnknown() {
			branch := branchAttr.(types.String).ValueString()
			gitRepository.Branch = &branch
		}

		if providerAttr, ok := gitRepositoryAttrs["provider"]; ok && !providerAttr.IsNull() && !providerAttr.IsUnknown() {
			providerValue := providerAttr.(types.String).ValueString()
			provider, err := qovery.NewGitProviderEnumFromValue(providerValue)
			if err != nil {
				return nil, fmt.Errorf("invalid eks_anywhere_parameters.git_repository.provider: %w", err)
			}
			gitRepository.Provider = provider
		}

		eksAnywhereParams := qovery.NewClusterInfrastructureEksAnywhereParameters(*gitRepository, yamlFilePath)

		if clusterBackupAttr, ok := eksAnywhereAttrs[infraChartsClusterBackupKey]; ok && !clusterBackupAttr.IsNull() && !clusterBackupAttr.IsUnknown() {
			clusterBackupObj := clusterBackupAttr.(types.Object)
			clusterBackupAttrs := clusterBackupObj.Attributes()

			s3Attr, ok := clusterBackupAttrs["s3"]
			if !ok || s3Attr.IsNull() || s3Attr.IsUnknown() {
				return nil, fmt.Errorf("eks_anywhere_parameters.cluster_backup.s3 is required")
			}
			s3Obj := s3Attr.(types.Object)
			s3Attrs := s3Obj.Attributes()

			bucketAttr, ok := s3Attrs["bucket"]
			if !ok || bucketAttr.IsNull() || bucketAttr.IsUnknown() {
				return nil, fmt.Errorf("eks_anywhere_parameters.cluster_backup.s3.bucket is required")
			}
			regionAttr, ok := s3Attrs["region"]
			if !ok || regionAttr.IsNull() || regionAttr.IsUnknown() {
				return nil, fmt.Errorf("eks_anywhere_parameters.cluster_backup.s3.region is required")
			}
			roleArnAttr, ok := s3Attrs["role_arn"]
			if !ok || roleArnAttr.IsNull() || roleArnAttr.IsUnknown() {
				return nil, fmt.Errorf("eks_anywhere_parameters.cluster_backup.s3.role_arn is required")
			}

			clusterBackupS3 := qovery.ClusterInfrastructureEksAnywhereBackupS3Parameters{
				Bucket:  bucketAttr.(types.String).ValueString(),
				Region:  regionAttr.(types.String).ValueString(),
				RoleArn: roleArnAttr.(types.String).ValueString(),
			}
			if keyPrefixAttr, ok := s3Attrs["key_prefix"]; ok && !keyPrefixAttr.IsNull() && !keyPrefixAttr.IsUnknown() {
				keyPrefix := keyPrefixAttr.(types.String).ValueString()
				clusterBackupS3.KeyPrefix = &keyPrefix
			}

			clusterBackup := qovery.ClusterInfrastructureEksAnywhereBackupParameters{
				S3: clusterBackupS3,
			}
			if enabledAttr, ok := clusterBackupAttrs["enabled"]; ok && !enabledAttr.IsNull() && !enabledAttr.IsUnknown() {
				enabled := enabledAttr.(types.Bool).ValueBool()
				clusterBackup.Enabled = &enabled
			}

			eksAnywhereParams.ClusterBackup = &clusterBackup
		}

		params.EksAnywhereParameters = eksAnywhereParams
	}

	return params, nil
}

// fromQoveryInfrastructureChartsParameters converts Qovery API infrastructure charts parameters to Terraform format
func fromQoveryInfrastructureChartsParameters(params *qovery.ClusterInfrastructureChartsParameters) types.Object {
	attrTypes := createInfrastructureChartsParametersAttrTypes()

	if params == nil {
		return types.ObjectNull(attrTypes)
	}

	attrVals := make(map[string]attr.Value)

	// Convert nginx parameters
	nginxAttrTypes := attrTypes[infraChartsNginxKey].(types.ObjectType).AttrTypes
	if params.NginxParameters != nil {
		nginx := params.NginxParameters
		nginxVals := map[string]attr.Value{
			"replica_count":                             types.Int64Null(),
			"default_ssl_certificate":                   types.StringNull(),
			"publish_status_address":                    types.StringNull(),
			"annotation_metal_lb_load_balancer_ips":     types.StringNull(),
			"annotation_external_dns_kubernetes_target": types.StringNull(),
		}
		if nginx.ReplicaCount != nil {
			nginxVals["replica_count"] = types.Int64Value(int64(*nginx.ReplicaCount))
		}
		if nginx.DefaultSslCertificate != nil {
			nginxVals["default_ssl_certificate"] = types.StringValue(*nginx.DefaultSslCertificate)
		}
		if nginx.PublishStatusAddress != nil {
			nginxVals["publish_status_address"] = types.StringValue(*nginx.PublishStatusAddress)
		}
		if nginx.AnnotationMetalLbLoadBalancerIps != nil {
			nginxVals["annotation_metal_lb_load_balancer_ips"] = types.StringValue(*nginx.AnnotationMetalLbLoadBalancerIps)
		}
		if nginx.AnnotationExternalDnsKubernetesTarget != nil {
			nginxVals["annotation_external_dns_kubernetes_target"] = types.StringValue(*nginx.AnnotationExternalDnsKubernetesTarget)
		}
		attrVals[infraChartsNginxKey] = types.ObjectValueMust(nginxAttrTypes, nginxVals)
	} else {
		attrVals[infraChartsNginxKey] = types.ObjectNull(nginxAttrTypes)
	}

	// Convert cert manager parameters
	certManagerAttrTypes := attrTypes[infraChartsCertManagerKey].(types.ObjectType).AttrTypes
	if params.CertManagerParameters != nil {
		certManager := params.CertManagerParameters
		certManagerVals := map[string]attr.Value{
			"kubernetes_namespace": types.StringNull(),
		}
		if certManager.KubernetesNamespace != nil {
			certManagerVals["kubernetes_namespace"] = types.StringValue(*certManager.KubernetesNamespace)
		}
		attrVals[infraChartsCertManagerKey] = types.ObjectValueMust(certManagerAttrTypes, certManagerVals)
	} else {
		attrVals[infraChartsCertManagerKey] = types.ObjectNull(certManagerAttrTypes)
	}

	// Convert metal LB parameters
	metalLbAttrTypes := attrTypes[infraChartsMetalLbKey].(types.ObjectType).AttrTypes
	if params.MetalLbParameters != nil {
		metalLb := params.MetalLbParameters
		metalLbVals := map[string]attr.Value{
			"ip_address_pools": types.ListNull(types.StringType),
		}
		if len(metalLb.IpAddressPools) > 0 {
			poolVals := make([]attr.Value, len(metalLb.IpAddressPools))
			for i, pool := range metalLb.IpAddressPools {
				poolVals[i] = types.StringValue(pool)
			}
			metalLbVals["ip_address_pools"] = types.ListValueMust(types.StringType, poolVals)
		}
		attrVals[infraChartsMetalLbKey] = types.ObjectValueMust(metalLbAttrTypes, metalLbVals)
	} else {
		attrVals[infraChartsMetalLbKey] = types.ObjectNull(metalLbAttrTypes)
	}

	// Convert EKS Anywhere parameters
	eksAnywhereAttrTypes := attrTypes[infraChartsEksAnywhereKey].(types.ObjectType).AttrTypes
	if params.EksAnywhereParameters != nil {
		eksAnywhere := params.EksAnywhereParameters

		gitRepositoryAttrTypes := eksAnywhereAttrTypes["git_repository"].(types.ObjectType).AttrTypes
		gitRepositoryVals := map[string]attr.Value{
			"url":          types.StringValue(eksAnywhere.GitRepository.Url),
			"git_token_id": types.StringValue(eksAnywhere.GitRepository.GitTokenId),
			"commit_id":    types.StringNull(),
			"branch":       types.StringNull(),
			"provider":     types.StringNull(),
		}
		if eksAnywhere.GitRepository.CommitId != nil {
			gitRepositoryVals["commit_id"] = types.StringValue(*eksAnywhere.GitRepository.CommitId)
		}
		if eksAnywhere.GitRepository.Branch != nil {
			gitRepositoryVals["branch"] = types.StringValue(*eksAnywhere.GitRepository.Branch)
		}
		if eksAnywhere.GitRepository.Provider != nil {
			gitRepositoryVals["provider"] = types.StringValue(string(*eksAnywhere.GitRepository.Provider))
		}

		eksAnywhereVals := map[string]attr.Value{
			"yaml_file_path": types.StringValue(eksAnywhere.YamlFilePath),
			"git_repository": types.ObjectValueMust(gitRepositoryAttrTypes, gitRepositoryVals),
			infraChartsClusterBackupKey: types.ObjectNull(
				eksAnywhereAttrTypes[infraChartsClusterBackupKey].(types.ObjectType).AttrTypes,
			),
		}

		clusterBackupAttrTypes := eksAnywhereAttrTypes[infraChartsClusterBackupKey].(types.ObjectType).AttrTypes
		clusterBackupS3AttrTypes := clusterBackupAttrTypes["s3"].(types.ObjectType).AttrTypes
		if eksAnywhere.ClusterBackup != nil {
			clusterBackupVals := map[string]attr.Value{
				"enabled": types.BoolNull(),
				"s3":      types.ObjectNull(clusterBackupS3AttrTypes),
			}

			if eksAnywhere.ClusterBackup.Enabled != nil {
				clusterBackupVals["enabled"] = types.BoolValue(*eksAnywhere.ClusterBackup.Enabled)
			}

			s3 := eksAnywhere.ClusterBackup.S3
			s3Vals := map[string]attr.Value{
				"bucket":     types.StringValue(s3.Bucket),
				"region":     types.StringValue(s3.Region),
				"role_arn":   types.StringValue(s3.RoleArn),
				"key_prefix": types.StringNull(),
			}
			if s3.KeyPrefix != nil {
				s3Vals["key_prefix"] = types.StringValue(*s3.KeyPrefix)
			}
			clusterBackupVals["s3"] = types.ObjectValueMust(clusterBackupS3AttrTypes, s3Vals)

			eksAnywhereVals[infraChartsClusterBackupKey] = types.ObjectValueMust(clusterBackupAttrTypes, clusterBackupVals)
		} else if rawClusterBackup, ok := eksAnywhere.AdditionalProperties[infraChartsClusterBackupKey]; ok {
			if clusterBackupRawMap, ok := rawClusterBackup.(map[string]interface{}); ok {
				clusterBackupVals := map[string]attr.Value{
					"enabled": types.BoolNull(),
					"s3":      types.ObjectNull(clusterBackupS3AttrTypes),
				}

				if enabledRaw, ok := clusterBackupRawMap["enabled"].(bool); ok {
					clusterBackupVals["enabled"] = types.BoolValue(enabledRaw)
				}

				if s3Raw, ok := clusterBackupRawMap["s3"].(map[string]interface{}); ok {
					s3Vals := map[string]attr.Value{
						"bucket":     types.StringNull(),
						"region":     types.StringNull(),
						"role_arn":   types.StringNull(),
						"key_prefix": types.StringNull(),
					}
					if bucketRaw, ok := s3Raw["bucket"].(string); ok {
						s3Vals["bucket"] = types.StringValue(bucketRaw)
					}
					if regionRaw, ok := s3Raw["region"].(string); ok {
						s3Vals["region"] = types.StringValue(regionRaw)
					}
					if roleArnRaw, ok := s3Raw["role_arn"].(string); ok {
						s3Vals["role_arn"] = types.StringValue(roleArnRaw)
					}
					if keyPrefixRaw, ok := s3Raw["key_prefix"].(string); ok {
						s3Vals["key_prefix"] = types.StringValue(keyPrefixRaw)
					}
					clusterBackupVals["s3"] = types.ObjectValueMust(clusterBackupS3AttrTypes, s3Vals)
				}

				eksAnywhereVals[infraChartsClusterBackupKey] = types.ObjectValueMust(clusterBackupAttrTypes, clusterBackupVals)
			}
		}

		attrVals[infraChartsEksAnywhereKey] = types.ObjectValueMust(eksAnywhereAttrTypes, eksAnywhereVals)
	} else {
		attrVals[infraChartsEksAnywhereKey] = types.ObjectNull(eksAnywhereAttrTypes)
	}

	return types.ObjectValueMust(attrTypes, attrVals)
}
