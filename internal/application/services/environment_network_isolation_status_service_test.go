//go:build unit

package services_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/application/services"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// networkIsolationStatusCases holds every state with each reason the API pairs it with.
var networkIsolationStatusCases = []struct {
	TestName string
	Isolated bool
	State    qovery.EnvironmentNetworkIsolationStateEnum
	Reason   *qovery.EnvironmentNetworkIsolationReasonEnum
}{
	{TestName: "applied_reason_null", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_APPLIED},
	{TestName: "applied_catalog_managed_base_policy_only", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_APPLIED, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_BASE_POLICY_ONLY.Ptr()},
	{TestName: "not_applied_isolation_off", Isolated: false, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_NOT_APPLIED, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ISOLATION_OFF.Ptr()},
	{TestName: "not_applied_kill_switch_on", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_NOT_APPLIED, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_KILL_SWITCH_ON.Ptr()},
	{TestName: "pending_redeploy_kill_switch_on", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_PENDING_REDEPLOY, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_KILL_SWITCH_ON.Ptr()},
	{TestName: "not_applied_cluster_not_supported", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_NOT_APPLIED, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_CLUSTER_NOT_SUPPORTED.Ptr()},
	{TestName: "not_applied_argocd_discovered", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_NOT_APPLIED, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ARGOCD_DISCOVERED.Ptr()},
	{TestName: "pending_redeploy_never_deployed", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_PENDING_REDEPLOY, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_NEVER_DEPLOYED.Ptr()},
	{TestName: "pending_redeploy_settings_changed", Isolated: false, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_PENDING_REDEPLOY, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_SETTINGS_CHANGED.Ptr()},
	{TestName: "pending_redeploy_last_deployment_failed", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_PENDING_REDEPLOY, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_LAST_DEPLOYMENT_FAILED.Ptr()},
	{TestName: "pending_redeploy_engine_outdated", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_PENDING_REDEPLOY, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ENGINE_OUTDATED.Ptr()},
	{TestName: "unknown_engine_version_unknown", Isolated: true, State: qovery.ENVIRONMENTNETWORKISOLATIONSTATEENUM_UNKNOWN, Reason: qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ENGINE_VERSION_UNKNOWN.Ptr()},
}

// newNetworkIsolationStatusAPI answers GET /environment/{id}/networkIsolationStatus with status
// and body, and any other request with a test failure.
func newNetworkIsolationStatusAPI(t *testing.T, environmentID string, status int, body string) environment.NetworkIsolationStatusService {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet || r.URL.Path != "/environment/"+environmentID+"/networkIsolationStatus" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	svc, err := services.New(services.WithQoveryRepository("test-token", "test", server.URL, server.Client()))
	require.NoError(t, err)
	return svc.EnvironmentIsolationStatus
}

func TestEnvironmentNetworkIsolationStatusService_CasesCoverEveryValue(t *testing.T) {
	t.Parallel()

	states := map[qovery.EnvironmentNetworkIsolationStateEnum]bool{}
	reasons := map[qovery.EnvironmentNetworkIsolationReasonEnum]bool{}
	for _, tc := range networkIsolationStatusCases {
		states[tc.State] = true
		if tc.Reason != nil {
			reasons[*tc.Reason] = true
		}
	}
	assert.Len(t, states, len(qovery.AllowedEnvironmentNetworkIsolationStateEnumEnumValues))
	assert.Len(t, reasons, len(qovery.AllowedEnvironmentNetworkIsolationReasonEnumEnumValues))
}

func TestEnvironmentNetworkIsolationStatusService_Get(t *testing.T) {
	t.Parallel()

	for _, tc := range networkIsolationStatusCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			environmentID := uuid.NewString()
			raw, err := json.Marshal(map[string]any{"isolated": tc.Isolated, "state": tc.State, "reason": tc.Reason})
			require.NoError(t, err)
			svc := newNetworkIsolationStatusAPI(t, environmentID, http.StatusOK, string(raw))

			status, err := svc.Get(context.Background(), environmentID)
			require.NoError(t, err)
			assert.Equal(t, tc.Isolated, status.Isolated)
			assert.Equal(t, string(tc.State), status.State)
			if tc.Reason == nil {
				assert.Nil(t, status.Reason, "a null reason stays null")
			} else {
				require.NotNil(t, status.Reason)
				assert.Equal(t, string(*tc.Reason), *status.Reason)
			}
		})
	}
}

func TestEnvironmentNetworkIsolationStatusService_GetFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName string
		Status   int
		Body     string
		Expected []string
	}{
		{
			TestName: "not_found",
			Status:   http.StatusNotFound,
			Body:     `{"status":404,"detail":"Environment not found"}`,
			Expected: []string{"404 Not Found", "Environment not found"},
		},
		{
			TestName: "forbidden",
			Status:   http.StatusForbidden,
			Body:     `{"status":403,"detail":"Access denied"}`,
			Expected: []string{"403 Forbidden", "Access denied"},
		},
		{
			TestName: "null_body",
			Status:   http.StatusOK,
			Body:     `null`,
			Expected: []string{environment.ErrEmptyNetworkIsolationStatus.Error()},
		},
		{
			TestName: "empty_body",
			Status:   http.StatusOK,
			Body:     ``,
			Expected: []string{environment.ErrEmptyNetworkIsolationStatus.Error()},
		},
		{
			TestName: "state_this_client_does_not_know",
			Status:   http.StatusOK,
			Body:     `{"isolated":true,"state":"PARTIALLY_APPLIED","reason":null}`,
			Expected: []string{"PARTIALLY_APPLIED is not a valid EnvironmentNetworkIsolationStateEnum", "upgrade the Qovery provider to read it"},
		},
		{
			TestName: "reason_this_client_does_not_know",
			Status:   http.StatusOK,
			Body:     `{"isolated":true,"state":"NOT_APPLIED","reason":"NEW_REASON"}`,
			Expected: []string{"NEW_REASON is not a valid EnvironmentNetworkIsolationReasonEnum", "upgrade the Qovery provider to read it"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			environmentID := uuid.NewString()
			svc := newNetworkIsolationStatusAPI(t, environmentID, tc.Status, tc.Body)

			status, err := svc.Get(context.Background(), environmentID)
			require.Error(t, err)
			assert.Nil(t, status)
			assert.Contains(t, err.Error(), environment.ErrFailedToGetNetworkIsolationStatus.Error())
			assert.Contains(t, err.Error(), "Could not read environment network isolation status '"+environmentID+"'")
			for _, expected := range tc.Expected {
				assert.Contains(t, err.Error(), expected)
			}
			if tc.Status != http.StatusOK {
				assert.NotContains(t, err.Error(), "upgrade the Qovery provider", "an upgrade doesn't help with an API error")
			}
		})
	}
}

func TestEnvironmentNetworkIsolationStatusService_GetRefusesAnInvalidID(t *testing.T) {
	t.Parallel()

	svc := newNetworkIsolationStatusAPI(t, uuid.NewString(), http.StatusOK, `{}`)

	_, err := svc.Get(context.Background(), "production")
	require.Error(t, err)
	assert.Contains(t, err.Error(), environment.ErrInvalidEnvironmentIDParam.Error())
}
