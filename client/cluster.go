package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/client/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/advanced_settings"
)

type ClusterResponse struct {
	OrganizationID       string
	ClusterResponse      *qovery.Cluster
	ClusterInfo          *qovery.ClusterCloudProviderInfo
	ClusterRoutingTable  *ClusterRoutingTable
	AdvancedSettingsJson string
}

type ClusterUpsertParams struct {
	ClusterRequest              qovery.ClusterRequest
	ClusterCloudProviderRequest *qovery.ClusterCloudProviderInfoRequest
	ClusterRoutingTable         ClusterRoutingTable
	AdvancedSettingsJson        string
	ForceUpdate                 bool
	DesiredState                qovery.ClusterStateEnum
}

func (c *Client) CreateCluster(ctx context.Context, organizationID string, params *ClusterUpsertParams) (*ClusterResponse, *apierrors.APIError) {
	cluster, res, err := c.api.ClustersAPI.
		CreateCluster(ctx, organizationID).
		ClusterRequest(params.ClusterRequest).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewCreateError(apierrors.APIResourceCluster, params.ClusterRequest.Name, res, err)
	}
	return c.updateCluster(ctx, organizationID, cluster, params)
}

func (c *Client) GetCluster(ctx context.Context, organizationID string, clusterID string, advancedSettingsFromState string, isTriggeredFromImport bool) (*ClusterResponse, *apierrors.APIError) {
	cluster, apiErr := c.getClusterByID(ctx, organizationID, clusterID)
	if apiErr != nil {
		return nil, apiErr
	}

	clusterInfo, res, err := c.api.ClustersAPI.
		GetOrganizationCloudProviderInfo(ctx, organizationID, cluster.Id).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewReadError(apierrors.APIResourceClusterCloudProvider, cluster.Id, res, err)
	}

	clusterRoutingTable, apiErr := c.getClusterRoutingTable(ctx, organizationID, clusterID)
	if apiErr != nil {
		return nil, apiErr
	}

	advancedSettingsJson, err := advanced_settings.NewClusterAdvancedSettingsService(c.api.GetConfig()).ReadClusterAdvancedSettings(ctx, organizationID, clusterID, advancedSettingsFromState, isTriggeredFromImport)
	if err != nil {
		return nil, apierrors.NewReadError(apierrors.APIResourceClusterAdvancedSettings, cluster.Id, nil, err)
	}

	return &ClusterResponse{
		OrganizationID:       organizationID,
		ClusterResponse:      cluster,
		ClusterRoutingTable:  clusterRoutingTable,
		ClusterInfo:          clusterInfo,
		AdvancedSettingsJson: *advancedSettingsJson,
	}, nil
}

func (c *Client) UpdateCluster(ctx context.Context, organizationID string, clusterID string, params *ClusterUpsertParams) (*ClusterResponse, *apierrors.APIError) {
	current, apiErr := c.getClusterByID(ctx, organizationID, clusterID)
	if apiErr != nil {
		return nil, apiErr
	}
	preserveUnmanagedClusterFields(&params.ClusterRequest, current)

	cluster, res, err := c.api.ClustersAPI.
		EditCluster(ctx, organizationID, clusterID).
		ClusterRequest(params.ClusterRequest).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceCluster, clusterID, res, err)
	}

	return c.updateCluster(ctx, organizationID, cluster, params)
}

// KEDA profile keys of the cluster `keda` object. client-go's ClusterKeda only models `enabled`,
// so the profiles travel as additional properties.
const (
	clusterKedaAvailabilityProfileKey = "availability_profile"
	clusterKedaResourceProfileKey     = "resource_profile"
)

// preserveUnmanagedClusterFields copies onto an edit request the current value of the fields the
// provider does not manage, which the API resets to a default when the request omits them:
//   - disk_size (cor-775): the attribute did not exist before, so older states have none.
//   - metrics_parameters: set from the Console, not exposed in the Terraform schema.
//   - keda availability_profile and resource_profile: set from the Console, not exposed in the
//     Terraform schema. q-core resets an omitted profile to NORMAL.
func preserveUnmanagedClusterFields(request *qovery.ClusterRequest, current *qovery.Cluster) {
	if request.DiskSize == nil {
		request.DiskSize = current.DiskSize
	}
	if request.MetricsParameters == nil {
		request.MetricsParameters = current.MetricsParameters
	}
	if request.Keda != nil && current.Keda != nil {
		for _, key := range []string{clusterKedaAvailabilityProfileKey, clusterKedaResourceProfileKey} {
			value, ok := current.Keda.AdditionalProperties[key]
			if !ok {
				continue
			}
			if request.Keda.AdditionalProperties == nil {
				request.Keda.AdditionalProperties = map[string]interface{}{}
			}
			request.Keda.AdditionalProperties[key] = value
		}
	}
}

func (c *Client) DeleteCluster(ctx context.Context, organizationID string, clusterID string) *apierrors.APIError {
	finalStateChecker := newClusterFinalStateCheckerWaitFunc(c, organizationID, clusterID)
	if apiErr := wait(ctx, finalStateChecker); apiErr != nil {
		return apiErr
	}

	res, err := c.api.ClustersAPI.
		DeleteCluster(ctx, organizationID, clusterID).
		Execute()
	if err != nil || res.StatusCode >= 300 {
		return apierrors.NewDeleteError(apierrors.APIResourceCluster, clusterID, res, err)
	}

	checker := newClusterStatusCheckerWaitFunc(c, organizationID, clusterID, "DELETED")
	if apiErr := wait(ctx, checker); apiErr != nil {
		return apiErr
	}
	return nil
}

// getClusterByID lists the organization clusters and picks the one with the given ID: the API has
// no single-cluster GET. The list call intermittently returns 500 (QOV-2356); the HTTP client
// retries it like every transient API failure.
func (c *Client) getClusterByID(ctx context.Context, organizationID string, clusterID string) (*qovery.Cluster, *apierrors.APIError) {
	clusters, res, err := c.api.ClustersAPI.
		ListOrganizationCluster(ctx, organizationID).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewReadError(apierrors.APIResourceCluster, clusterID, res, err)
	}

	for _, cluster := range clusters.GetResults() {
		if cluster.Id == clusterID {
			return &cluster, nil
		}
	}

	// NOTE: Force status 404 since we didn't find the cluster.
	// The status is used to generate the proper error return by the provider.
	res.StatusCode = 404
	return nil, apierrors.NewReadError(apierrors.APIResourceCluster, clusterID, res, nil)
}

func (c *Client) updateCluster(ctx context.Context, organizationID string, cluster *qovery.Cluster, params *ClusterUpsertParams) (*ClusterResponse, *apierrors.APIError) {
	if params.ClusterCloudProviderRequest != nil {
		_, res, err := c.api.ClustersAPI.
			SpecifyClusterCloudProviderInfo(ctx, organizationID, cluster.Id).
			ClusterCloudProviderInfoRequest(*params.ClusterCloudProviderRequest).
			Execute()
		if err != nil || res.StatusCode >= 400 {
			return nil, apierrors.NewUpdateError(apierrors.APIResourceClusterCloudProvider, cluster.Id, res, err)
		}
	}

	clusterInfo, res, err := c.api.ClustersAPI.
		GetOrganizationCloudProviderInfo(ctx, organizationID, cluster.Id).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return nil, apierrors.NewReadError(apierrors.APIResourceClusterCloudProvider, cluster.Id, res, err)
	}

	clusterRoutingTable, apiErr := c.syncClusterRoutingTable(ctx, organizationID, cluster.Id, params.ClusterRoutingTable)
	if apiErr != nil {
		return nil, apiErr
	}

	err = advanced_settings.NewClusterAdvancedSettingsService(c.api.GetConfig()).UpdateClusterAdvancedSettings(ctx, organizationID, cluster.Id, params.AdvancedSettingsJson)
	if err != nil {
		return nil, apierrors.NewUpdateError(apierrors.APIResourceClusterAdvancedSettings, cluster.Id, nil, err)
	}

	clusterStatus, apiErr := c.updateClusterStatus(ctx, organizationID, cluster, params.DesiredState, params.ForceUpdate)
	if apiErr != nil {
		return nil, apiErr
	}
	cluster.Status = clusterStatus

	// Get cluster because after the updateClusterStatus (that may deploy the cluster), the InfrastructureOutputs can change.
	updatedCluster, apiErr := c.getClusterByID(ctx, organizationID, cluster.Id)
	if apiErr == nil {
		cluster.InfrastructureOutputs = updatedCluster.InfrastructureOutputs
	}

	return &ClusterResponse{
		OrganizationID:       organizationID,
		ClusterResponse:      cluster,
		ClusterRoutingTable:  clusterRoutingTable,
		ClusterInfo:          clusterInfo,
		AdvancedSettingsJson: params.AdvancedSettingsJson,
	}, nil
}

// GetClusterKubeconfig sends the request itself: the generated client asks for
// `Accept: application/json` because the spec lists a JSON 403 body, and the endpoint only
// produces `application/x-yaml`.
func (c *Client) GetClusterKubeconfig(ctx context.Context, organizationID string, clusterID string) (string, *apierrors.APIError) {
	cfg := c.api.GetConfig()
	endpoint := strings.TrimRight(cfg.Servers[0].URL, "/") + "/organization/" + url.PathEscape(organizationID) + "/cluster/" + url.PathEscape(clusterID) + "/kubeconfig"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", apierrors.NewReadError(apierrors.APIResourceCluster, clusterID, nil, err)
	}
	for header, value := range cfg.DefaultHeader {
		req.Header.Set(header, value)
	}
	req.Header.Set("User-Agent", cfg.UserAgent)
	req.Header.Set("Accept", "application/x-yaml")

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return "", apierrors.NewReadError(apierrors.APIResourceCluster, clusterID, res, err)
	}
	if res.StatusCode >= 300 {
		return "", apierrors.NewReadError(apierrors.APIResourceCluster, clusterID, res, errors.New(res.Status))
	}
	defer res.Body.Close()

	kubeconfig, err := io.ReadAll(res.Body)
	if err != nil {
		return "", apierrors.NewReadError(apierrors.APIResourceCluster, clusterID, nil, err)
	}
	return string(kubeconfig), nil
}

func (c *Client) SetClusterKubeconfig(ctx context.Context, organizationID string, clusterID string, kubeconfig string) *apierrors.APIError {
	res, err := c.api.ClustersAPI.
		EditClusterKubeconfig(ctx, organizationID, clusterID).
		Body(kubeconfig).
		Execute()
	if err != nil || res.StatusCode >= 400 {
		return apierrors.NewUpdateError(apierrors.APIResourceCluster, clusterID, res, err)
	}
	return nil
}
