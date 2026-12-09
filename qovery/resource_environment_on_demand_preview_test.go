//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// TestEnvironmentOnDemandPreviewPlan runs the schema's plan modifiers of on_demand_preview in order.
func TestEnvironmentOnDemandPreviewPlan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	environmentResource{}.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	attribute, ok := schemaResp.Schema.Attributes["on_demand_preview"].(schema.BoolAttribute)
	require.True(t, ok)
	require.True(t, attribute.Optional)
	require.True(t, attribute.Computed)

	existingResource := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})}
	noResource := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, nil)}

	testCases := []struct {
		TestName     string
		State        tfsdk.State
		ConfigValue  types.Bool
		StateValue   types.Bool
		ExpectedPlan types.Bool
	}{
		{TestName: "create_unset_plans_false", State: noResource, ConfigValue: types.BoolNull(), StateValue: types.BoolNull(), ExpectedPlan: types.BoolValue(false)},
		{TestName: "create_true_plans_true", State: noResource, ConfigValue: types.BoolValue(true), StateValue: types.BoolNull(), ExpectedPlan: types.BoolValue(true)},
		{TestName: "create_unknown_stays_unknown", State: noResource, ConfigValue: types.BoolUnknown(), StateValue: types.BoolNull(), ExpectedPlan: types.BoolUnknown()},
		{TestName: "update_unset_plans_prior_true", State: existingResource, ConfigValue: types.BoolNull(), StateValue: types.BoolValue(true), ExpectedPlan: types.BoolValue(true)},
		{TestName: "update_unset_plans_prior_false", State: existingResource, ConfigValue: types.BoolNull(), StateValue: types.BoolValue(false), ExpectedPlan: types.BoolValue(false)},
		{TestName: "update_declared_plans_config", State: existingResource, ConfigValue: types.BoolValue(false), StateValue: types.BoolValue(true), ExpectedPlan: types.BoolValue(false)},
		{TestName: "state_from_before_the_attribute_stays_unknown", State: existingResource, ConfigValue: types.BoolNull(), StateValue: types.BoolNull(), ExpectedPlan: types.BoolUnknown()},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			// The framework plans an unconfigured Computed attribute as unknown before the modifiers run.
			planValue := tc.ConfigValue
			if planValue.IsNull() {
				planValue = types.BoolUnknown()
			}

			resp := &planmodifier.BoolResponse{PlanValue: planValue}
			for _, modifier := range attribute.PlanModifiers {
				req := planmodifier.BoolRequest{
					Path:        path.Root("on_demand_preview"),
					State:       tc.State,
					ConfigValue: tc.ConfigValue,
					StateValue:  tc.StateValue,
					PlanValue:   resp.PlanValue,
				}
				modifier.PlanModifyBool(ctx, req, resp)
			}

			assert.Equal(t, tc.ExpectedPlan, resp.PlanValue)
		})
	}
}

func TestEnvironmentUpdateRequestOnDemandPreviewFollowsConfig(t *testing.T) {
	t.Parallel()

	plan := Environment{Name: types.StringValue("staging"), Mode: types.StringValue("DEVELOPMENT"), OnDemandPreview: types.BoolValue(true)}

	request, err := plan.toUpdateEnvironmentRequest(Environment{}, nil, types.BoolNull())
	require.NoError(t, err)
	assert.Nil(t, request.OnDemandPreview, "an omitted attribute plans the prior value, which must not be written")

	request, err = plan.toUpdateEnvironmentRequest(Environment{}, nil, types.BoolValue(true))
	require.NoError(t, err)
	require.NotNil(t, request.OnDemandPreview)
	assert.True(t, *request.OnDemandPreview)
}

func TestEnvironmentOnDemandPreviewFromAPI(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	onDemandPreview := true
	env := &environment.Environment{OnDemandPreview: &onDemandPreview}
	prior := priorWithAliases(ctx, nil, nil)
	prior.OnDemandPreview = types.BoolValue(false)

	state := convertDomainEnvironmentToEnvironment(ctx, prior, env)
	assert.Equal(t, types.BoolValue(true), state.OnDemandPreview, "refresh records the API value, so a Console change shows in the plan")
}
