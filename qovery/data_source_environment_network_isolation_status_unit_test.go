//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	pkgerrors "github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// networkIsolationStatusService answers with the status and error it holds.
type networkIsolationStatusService struct {
	status        *environment.NetworkIsolationStatus
	err           error
	environmentID string
}

func (f *networkIsolationStatusService) Get(_ context.Context, environmentID string) (*environment.NetworkIsolationStatus, error) {
	f.environmentID = environmentID
	return f.status, f.err
}

func readNetworkIsolationStatus(t *testing.T, svc environment.NetworkIsolationStatusService, environmentID string) *datasource.ReadResponse {
	t.Helper()
	ctx := context.Background()
	ds := environmentNetworkIsolationStatusDataSource{service: svc}
	schemaResp := &datasource.SchemaResponse{}
	ds.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError())
	s := schemaResp.Schema

	config := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	require.False(t, config.SetAttribute(ctx, path.Root("environment_id"), environmentID).HasError())

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	ds.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: config.Raw}}, resp)
	return resp
}

func TestEnvironmentNetworkIsolationStatusDataSourceSchema(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	resp := &datasource.SchemaResponse{}
	environmentNetworkIsolationStatusDataSource{}.Schema(ctx, datasource.SchemaRequest{}, resp)
	require.False(t, resp.Diagnostics.HasError())

	environmentID, ok := resp.Schema.Attributes["environment_id"].(schema.StringAttribute)
	require.True(t, ok)
	assert.True(t, environmentID.Required)
	for value, valid := range map[string]bool{uuid.NewString(): true, "production": false} {
		var failed bool
		for _, v := range environmentID.Validators {
			r := &validator.StringResponse{}
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root("environment_id"), ConfigValue: types.StringValue(value)}, r)
			failed = failed || r.Diagnostics.HasError()
		}
		assert.Equal(t, valid, !failed, "environment_id %q", value)
	}

	for _, name := range []string{"isolated", "state", "reason"} {
		attribute := resp.Schema.Attributes[name]
		require.NotNil(t, attribute, name)
		assert.True(t, attribute.IsComputed(), name)
		assert.False(t, attribute.IsOptional(), name)
	}
}

// The read runs against the real schema: a model field without a schema attribute fails only at
// runtime.
func TestEnvironmentNetworkIsolationStatusDataSource_Read(t *testing.T) {
	t.Parallel()

	reason := func(r qovery.EnvironmentNetworkIsolationReasonEnum) *string {
		value := string(r)
		return &value
	}
	testCases := []struct {
		TestName string
		Status   environment.NetworkIsolationStatus
	}{
		{TestName: "applied_reason_null", Status: environment.NetworkIsolationStatus{Isolated: true, State: "APPLIED"}},
		{TestName: "applied_catalog_managed_base_policy_only", Status: environment.NetworkIsolationStatus{Isolated: true, State: "APPLIED", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_BASE_POLICY_ONLY)}},
		{TestName: "not_applied_isolation_off", Status: environment.NetworkIsolationStatus{Isolated: false, State: "NOT_APPLIED", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ISOLATION_OFF)}},
		{TestName: "not_applied_kill_switch_on", Status: environment.NetworkIsolationStatus{Isolated: true, State: "NOT_APPLIED", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_KILL_SWITCH_ON)}},
		{TestName: "pending_redeploy_kill_switch_on", Status: environment.NetworkIsolationStatus{Isolated: true, State: "PENDING_REDEPLOY", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_KILL_SWITCH_ON)}},
		{TestName: "not_applied_cluster_not_supported", Status: environment.NetworkIsolationStatus{Isolated: true, State: "NOT_APPLIED", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_CLUSTER_NOT_SUPPORTED)}},
		{TestName: "not_applied_argocd_discovered", Status: environment.NetworkIsolationStatus{Isolated: true, State: "NOT_APPLIED", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ARGOCD_DISCOVERED)}},
		{TestName: "pending_redeploy_never_deployed", Status: environment.NetworkIsolationStatus{Isolated: true, State: "PENDING_REDEPLOY", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_NEVER_DEPLOYED)}},
		{TestName: "pending_redeploy_settings_changed", Status: environment.NetworkIsolationStatus{Isolated: false, State: "PENDING_REDEPLOY", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_SETTINGS_CHANGED)}},
		{TestName: "pending_redeploy_last_deployment_failed", Status: environment.NetworkIsolationStatus{Isolated: true, State: "PENDING_REDEPLOY", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_LAST_DEPLOYMENT_FAILED)}},
		{TestName: "pending_redeploy_engine_outdated", Status: environment.NetworkIsolationStatus{Isolated: true, State: "PENDING_REDEPLOY", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ENGINE_OUTDATED)}},
		{TestName: "unknown_engine_version_unknown", Status: environment.NetworkIsolationStatus{Isolated: true, State: "UNKNOWN", Reason: reason(qovery.ENVIRONMENTNETWORKISOLATIONREASONENUM_ENGINE_VERSION_UNKNOWN)}},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			environmentID := uuid.NewString()
			svc := &networkIsolationStatusService{status: &tc.Status}
			resp := readNetworkIsolationStatus(t, svc, environmentID)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
			assert.Equal(t, environmentID, svc.environmentID)

			var got environmentNetworkIsolationStatusDataSourceModel
			require.False(t, resp.State.Get(context.Background(), &got).HasError())
			assert.Equal(t, types.StringValue(environmentID), got.EnvironmentId)
			assert.Equal(t, types.BoolValue(tc.Status.Isolated), got.Isolated)
			assert.Equal(t, types.StringValue(tc.Status.State), got.State)
			if tc.Status.Reason == nil {
				assert.True(t, got.Reason.IsNull(), "a null reason reads as null")
			} else {
				assert.Equal(t, types.StringValue(*tc.Status.Reason), got.Reason)
			}
		})
	}
}

func TestEnvironmentNetworkIsolationStatusDataSource_ReadFails(t *testing.T) {
	t.Parallel()

	environmentID := uuid.NewString()
	apiErr := pkgerrors.Wrap(
		pkgerrors.New("Could not read environment network isolation status '"+environmentID+"', unexpected error: 404 Not Found - Environment not found"),
		environment.ErrFailedToGetNetworkIsolationStatus.Error(),
	)
	resp := readNetworkIsolationStatus(t, &networkIsolationStatusService{err: apiErr}, environmentID)

	require.True(t, resp.Diagnostics.HasError())
	diag := resp.Diagnostics.Errors()[0]
	assert.Equal(t, "Error on environment network isolation status read", diag.Summary())
	assert.Contains(t, diag.Detail(), environmentID)
	assert.Contains(t, diag.Detail(), "404 Not Found")
	assert.True(t, resp.State.Raw.IsNull(), "a failed read records nothing")
}
