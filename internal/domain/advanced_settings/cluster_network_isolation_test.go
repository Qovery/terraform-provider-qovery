//go:build unit && !integration
// +build unit,!integration

package advanced_settings

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const networkIsolationDefaults = `{
  "loki.log_retention_in_week": 12,
  "network.isolation.new_environments_isolated": false,
  "network.isolation.disable_all_policies": false,
  "network.isolation.allowed_namespaces": [],
  "network.isolation.allowed_cidrs": []
}`

// The lists are in no sorted order: Qovery keeps the order it is given, and so must the provider.
const networkIsolationConfig = `{
  "network.isolation.new_environments_isolated": true,
  "network.isolation.disable_all_policies": false,
  "network.isolation.allowed_namespaces": ["tracing", "monitoring", "apm"],
  "network.isolation.allowed_cidrs": ["198.51.100.0/24", "192.0.2.0/24", "2001:db8::/32"]
}`

// requireUnsortedLists fails when a list of the fixture is in sorted order, since a provider that
// sorts the lists would then pass the order checks.
func requireUnsortedLists(t *testing.T, settings map[string]any) {
	t.Helper()
	for _, key := range []string{"network.isolation.allowed_namespaces", "network.isolation.allowed_cidrs"} {
		raw, ok := settings[key].([]any)
		require.True(t, ok, key)
		values := make([]string, 0, len(raw))
		for _, v := range raw {
			values = append(values, v.(string))
		}
		require.False(t, slices.IsSorted(values), "%s must not be sorted: %v", key, values)
	}
}

// clusterSettingsAPI serves the default and current cluster advanced settings, and keeps the
// body of each PUT, answered with putStatus and putBody.
type clusterSettingsAPI struct {
	mu        sync.Mutex
	current   string
	putStatus int
	putBody   string
	puts      []map[string]any
}

func newClusterSettingsAPI(t *testing.T, current string, putStatus int, putBody string) (*clusterSettingsAPI, *ClusterAdvancedSettingsService) {
	t.Helper()
	api := &clusterSettingsAPI{current: current, putStatus: putStatus, putBody: putBody}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/defaultClusterAdvancedSettings":
			_, _ = w.Write([]byte(networkIsolationDefaults))
		case r.Method == http.MethodGet && r.URL.Path == "/organization/org-1/cluster/cluster-1/advancedSettings":
			api.mu.Lock()
			_, _ = w.Write([]byte(api.current))
			api.mu.Unlock()
		case r.Method == http.MethodPut && r.URL.Path == "/organization/org-1/cluster/cluster-1/advancedSettings":
			raw, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			var body map[string]any
			assert.NoError(t, json.Unmarshal(raw, &body))
			api.mu.Lock()
			api.puts = append(api.puts, body)
			api.mu.Unlock()
			w.WriteHeader(api.putStatus)
			_, _ = w.Write([]byte(api.putBody))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	cfg := qovery.NewConfiguration()
	cfg.Servers = qovery.ServerConfigurations{{URL: server.URL}}
	cfg.DefaultHeader["Authorization"] = "Token test"
	return api, NewClusterAdvancedSettingsService(cfg)
}

func (api *clusterSettingsAPI) putBodies() []map[string]any {
	api.mu.Lock()
	defer api.mu.Unlock()
	return append([]map[string]any(nil), api.puts...)
}

func decodeClusterSettings(t *testing.T, raw string) map[string]any {
	t.Helper()
	var settings map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &settings))
	return settings
}

func TestClusterNetworkIsolationKeys_UpdateSendsTheListsInOrder(t *testing.T) {
	t.Parallel()
	requireUnsortedLists(t, decodeClusterSettings(t, networkIsolationConfig))

	current := `{"loki.log_retention_in_week": 12, "network.isolation.new_environments_isolated": false, "network.isolation.disable_all_policies": false, "network.isolation.allowed_namespaces": [], "network.isolation.allowed_cidrs": []}`
	api, svc := newClusterSettingsAPI(t, current, http.StatusOK, `{}`)

	require.NoError(t, svc.UpdateClusterAdvancedSettings(context.Background(), "org-1", "cluster-1", networkIsolationConfig))

	puts := api.putBodies()
	require.Len(t, puts, 1)
	expected := decodeClusterSettings(t, networkIsolationConfig)
	expected["loki.log_retention_in_week"] = float64(12)
	assert.Equal(t, expected, puts[0])
}

// Removing a key from the configuration keeps its value: the kill switch stays on and the
// allowed ranges stay allowed until the configuration writes false or [].
func TestClusterNetworkIsolationKeys_RemovedKeyKeepsItsValue(t *testing.T) {
	t.Parallel()

	current := `{"network.isolation.disable_all_policies": true, "network.isolation.allowed_cidrs": ["198.51.100.0/24"]}`
	api, svc := newClusterSettingsAPI(t, current, http.StatusOK, `{}`)

	require.NoError(t, svc.UpdateClusterAdvancedSettings(context.Background(), "org-1", "cluster-1", `{"network.isolation.allowed_namespaces": ["monitoring"]}`))

	puts := api.putBodies()
	require.Len(t, puts, 1)
	assert.Equal(t, true, puts[0]["network.isolation.disable_all_policies"])
	assert.Equal(t, []any{"198.51.100.0/24"}, puts[0]["network.isolation.allowed_cidrs"])
	assert.Equal(t, []any{"monitoring"}, puts[0]["network.isolation.allowed_namespaces"])
}

func TestClusterNetworkIsolationKeys_ReadRoundTripsInOrder(t *testing.T) {
	t.Parallel()
	requireUnsortedLists(t, decodeClusterSettings(t, networkIsolationConfig))

	_, svc := newClusterSettingsAPI(t, networkIsolationConfig, http.StatusOK, `{}`)

	read, err := svc.ReadClusterAdvancedSettings(context.Background(), "org-1", "cluster-1", networkIsolationConfig, false)
	require.NoError(t, err)
	assert.Equal(t, decodeClusterSettings(t, networkIsolationConfig), decodeClusterSettings(t, *read))
}

func TestClusterNetworkIsolationKeys_ChangeOutsideTerraformShowsOnRefresh(t *testing.T) {
	t.Parallel()

	changed := `{
  "network.isolation.new_environments_isolated": true,
  "network.isolation.disable_all_policies": true,
  "network.isolation.allowed_namespaces": ["tracing", "monitoring"],
  "network.isolation.allowed_cidrs": ["198.51.100.0/24"]
}`
	_, svc := newClusterSettingsAPI(t, changed, http.StatusOK, `{}`)

	read, err := svc.ReadClusterAdvancedSettings(context.Background(), "org-1", "cluster-1", networkIsolationConfig, false)
	require.NoError(t, err)
	assert.Equal(t, decodeClusterSettings(t, changed), decodeClusterSettings(t, *read), "refresh records the remote values, so the plan shows the difference")
}

func TestClusterNetworkIsolationKeys_RefusalKeepsQoveryBody(t *testing.T) {
	t.Parallel()

	refusal := `{"status":400,"detail":"network.isolation.allowed_namespaces: kube-system is a system namespace"}`
	_, svc := newClusterSettingsAPI(t, `{}`, http.StatusBadRequest, refusal)

	err := svc.UpdateClusterAdvancedSettings(context.Background(), "org-1", "cluster-1", `{"network.isolation.allowed_namespaces": ["kube-system"]}`)
	require.Error(t, err)
	assert.Equal(t, "Cannot update cluster advanced settings :"+refusal, err.Error())
}
