//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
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

const isolationRefusedMessage = "Network isolation cannot be turned on: the cluster's engine does not apply it yet"

// isolationEnvironmentService answers with the environment and error it holds, and keeps the
// requests it receives.
type isolationEnvironmentService struct {
	environment.Service
	env     *environment.Environment
	err     error
	created *environment.CreateServiceRequest
	updated *environment.UpdateServiceRequest
}

func (f *isolationEnvironmentService) Create(_ context.Context, _ string, request environment.CreateServiceRequest) (*environment.Environment, error) {
	f.created = &request
	return f.env, f.err
}

func (f *isolationEnvironmentService) Get(_ context.Context, _ string) (*environment.Environment, error) {
	return f.env, f.err
}

func (f *isolationEnvironmentService) Update(_ context.Context, _ string, request environment.UpdateServiceRequest) (*environment.Environment, error) {
	f.updated = &request
	return f.env, f.err
}

func newIsolationTestEnvironment(t *testing.T, isolated bool, ports []environment.IsolationOpenPort) *environment.Environment {
	t.Helper()
	env, err := environment.NewEnvironment(environment.NewEnvironmentParams{
		EnvironmentID: uuid.NewString(),
		ProjectID:     uuid.NewString(),
		ClusterID:     uuid.NewString(),
		Name:          "staging",
		Mode:          environment.ModeDevelopment.String(),
	})
	require.NoError(t, err)
	onDemandPreview := false
	env.OnDemandPreview = &onDemandPreview
	env.Isolated = &isolated
	env.IsolationOpenPorts = ports
	return env
}

// environmentValue returns a value of the resource schema holding env's identity and the given
// attributes, every other attribute null.
func environmentValue(t *testing.T, s schema.Schema, env *environment.Environment, attributes map[string]any) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	values := map[string]any{
		"project_id": env.ProjectID.String(),
		"cluster_id": env.ClusterID.String(),
		"name":       env.Name,
		"mode":       env.Mode.String(),
	}
	for name, value := range attributes {
		values[name] = value
	}
	for name, value := range values {
		require.False(t, plan.SetAttribute(ctx, path.Root(name), value).HasError(), name)
	}
	return plan.Raw
}

// planIsolated runs the schema's plan modifiers of isolated in order.
func planIsolated(t *testing.T, state tfsdk.State, configValue, stateValue types.Bool) types.Bool {
	t.Helper()
	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	environmentResource{}.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	attribute, ok := schemaResp.Schema.Attributes["isolated"].(schema.BoolAttribute)
	require.True(t, ok)

	// The framework plans an unconfigured Computed attribute as unknown before the modifiers run.
	planValue := configValue
	if planValue.IsNull() {
		planValue = types.BoolUnknown()
	}
	resp := &planmodifier.BoolResponse{PlanValue: planValue}
	for _, modifier := range attribute.PlanModifiers {
		modifier.PlanModifyBool(ctx, planmodifier.BoolRequest{
			Path:        path.Root("isolated"),
			State:       state,
			ConfigValue: configValue,
			StateValue:  stateValue,
			PlanValue:   resp.PlanValue,
		}, resp)
	}
	return resp.PlanValue
}

var (
	existingEnvironment = tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})}
	noEnvironment       = tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, nil)}
)

func TestEnvironmentIsolatedSchema(t *testing.T) {
	t.Parallel()

	var schemaResp resource.SchemaResponse
	environmentResource{}.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	attribute, ok := schemaResp.Schema.Attributes["isolated"].(schema.BoolAttribute)
	require.True(t, ok)

	assert.True(t, attribute.Optional)
	assert.True(t, attribute.Computed)
	assert.Nil(t, attribute.Default, "an unset value takes the cluster's default, never a provider default")
	assert.Len(t, attribute.PlanModifiers, 1)
	assert.NotContains(t, schemaResp.Schema.Attributes, "isolation_open_ports", "qovery_environment never manages the open ports")
}

func TestEnvironmentIsolatedPlan(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName     string
		State        tfsdk.State
		ConfigValue  types.Bool
		StateValue   types.Bool
		ExpectedPlan types.Bool
	}{
		{TestName: "create_unset_is_unknown_until_qovery_takes_the_cluster_default", State: noEnvironment, ConfigValue: types.BoolNull(), StateValue: types.BoolNull(), ExpectedPlan: types.BoolUnknown()},
		{TestName: "create_true_plans_true", State: noEnvironment, ConfigValue: types.BoolValue(true), StateValue: types.BoolNull(), ExpectedPlan: types.BoolValue(true)},
		{TestName: "create_false_plans_false", State: noEnvironment, ConfigValue: types.BoolValue(false), StateValue: types.BoolNull(), ExpectedPlan: types.BoolValue(false)},
		{TestName: "update_unset_keeps_prior_true", State: existingEnvironment, ConfigValue: types.BoolNull(), StateValue: types.BoolValue(true), ExpectedPlan: types.BoolValue(true)},
		{TestName: "update_unset_keeps_prior_false", State: existingEnvironment, ConfigValue: types.BoolNull(), StateValue: types.BoolValue(false), ExpectedPlan: types.BoolValue(false)},
		{TestName: "update_false_turns_isolation_off", State: existingEnvironment, ConfigValue: types.BoolValue(false), StateValue: types.BoolValue(true), ExpectedPlan: types.BoolValue(false)},
		{TestName: "update_true_turns_isolation_on", State: existingEnvironment, ConfigValue: types.BoolValue(true), StateValue: types.BoolValue(false), ExpectedPlan: types.BoolValue(true)},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.ExpectedPlan, planIsolated(t, tc.State, tc.ConfigValue, tc.StateValue))
		})
	}
}

func TestEnvironmentIsolatedRequests(t *testing.T) {
	t.Parallel()

	plan := Environment{Name: types.StringValue("staging"), Mode: types.StringValue("PRODUCTION")}

	for _, tc := range []struct {
		TestName string
		Plan     types.Bool
		Expected *bool
	}{
		{TestName: "create_unset_sends_nothing", Plan: types.BoolUnknown()},
		{TestName: "create_true", Plan: types.BoolValue(true), Expected: new(true)},
		{TestName: "create_false", Plan: types.BoolValue(false), Expected: new(false)},
	} {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			p := plan
			p.Isolated = tc.Plan
			request, err := p.toCreateEnvironmentRequest(nil)
			require.NoError(t, err)
			assert.Equal(t, tc.Expected, request.EnvironmentCreateRequest.Isolated)
		})
	}

	for _, tc := range []struct {
		TestName string
		Config   types.Bool
		Expected *bool
	}{
		{TestName: "update_unset_keeps_the_value", Config: types.BoolNull()},
		{TestName: "update_true", Config: types.BoolValue(true), Expected: new(true)},
		{TestName: "update_false", Config: types.BoolValue(false), Expected: new(false)},
	} {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			p := plan
			// An omitted attribute plans the prior value, which must not be written.
			p.Isolated = types.BoolValue(true)
			request, err := p.toUpdateEnvironmentRequest(Environment{}, nil, types.BoolNull(), tc.Config)
			require.NoError(t, err)
			assert.Equal(t, tc.Expected, request.EnvironmentUpdateRequest.Isolated)
			require.NotNil(t, request.EnvironmentUpdateRequest.Name)
			assert.Equal(t, "staging", *request.EnvironmentUpdateRequest.Name)
			require.NotNil(t, request.EnvironmentUpdateRequest.Mode)
			assert.Equal(t, environment.ModeProduction, *request.EnvironmentUpdateRequest.Mode)
		})
	}
}

// An unset isolated on a cluster whose default is true: unknown in the plan, true once Qovery
// creates the environment, and the framework plans no change after the apply.
func TestEnvironmentResource_CreateTakesTheClusterDefault(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	env := newIsolationTestEnvironment(t, true, nil)
	service := &isolationEnvironmentService{env: env}
	r := environmentResource{environmentService: service}
	s := schemaFor(t, r)

	config := testResourceValue(r, map[string]tftypes.Value{
		"project_id": tftypes.NewValue(tftypes.String, env.ProjectID.String()),
		"cluster_id": tftypes.NewValue(tftypes.String, env.ClusterID.String()),
		"name":       tftypes.NewValue(tftypes.String, env.Name),
	})
	createPlan := planTestResource(t, r, "qovery_environment", testNullResourceValue(r), config)
	require.Empty(t, createPlan.Diagnostics)
	planned := plannedTestResource(t, r, createPlan)

	var configIsolated, plannedIsolated types.Bool
	require.False(t, tfsdk.Config{Schema: s, Raw: config}.GetAttribute(ctx, path.Root("isolated"), &configIsolated).HasError())
	require.False(t, tfsdk.Plan{Schema: s, Raw: planned}.GetAttribute(ctx, path.Root("isolated"), &plannedIsolated).HasError())
	require.True(t, configIsolated.IsNull())
	require.True(t, plannedIsolated.IsUnknown(), "an unset isolated is unknown until Qovery takes the cluster default")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: testNullResourceValue(r)}}
	r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: config}, Plan: tfsdk.Plan{Schema: s, Raw: planned}}, resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	assert.Nil(t, service.created.EnvironmentCreateRequest.Isolated, "an unset isolated is left out of the create")
	var isolated types.Bool
	require.False(t, resp.State.GetAttribute(ctx, path.Root("isolated"), &isolated).HasError())
	assert.Equal(t, types.BoolValue(true), isolated)

	nextPlan := planTestResource(t, r, "qovery_environment", resp.State.Raw, config)
	require.Empty(t, nextPlan.Diagnostics)
	assert.Empty(t, nextPlan.RequiresReplace)
	assert.True(t, plannedTestResource(t, r, nextPlan).Equal(resp.State.Raw), "the next plan holds the state as is, so Terraform plans no change")

	// The framework marks unset Computed attributes unknown once anything else changes: isolated
	// must keep the recorded value then too.
	renamed := testResourceValue(r, map[string]tftypes.Value{
		"project_id": tftypes.NewValue(tftypes.String, env.ProjectID.String()),
		"cluster_id": tftypes.NewValue(tftypes.String, env.ClusterID.String()),
		"name":       tftypes.NewValue(tftypes.String, "renamed"),
	})
	renamePlan := planTestResource(t, r, "qovery_environment", resp.State.Raw, renamed)
	require.Empty(t, renamePlan.Diagnostics)
	var renamedIsolated types.Bool
	require.False(t, tfsdk.Plan{Schema: s, Raw: plannedTestResource(t, r, renamePlan)}.GetAttribute(ctx, path.Root("isolated"), &renamedIsolated).HasError())
	assert.Equal(t, types.BoolValue(true), renamedIsolated, "a rename plans no change to isolated")
}

// Qovery refuses a turn-on with a 400: the apply fails with its message and the state never
// claims isolation.
func TestEnvironmentResource_RefusedTurnOn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	refused := errors.New("failed to create environment: Could not create environment 'staging', unexpected error: 400 Bad Request - " + isolationRefusedMessage)

	t.Run("create_saves_nothing", func(t *testing.T) {
		t.Parallel()

		template := newIsolationTestEnvironment(t, false, nil)
		service := &isolationEnvironmentService{err: refused}
		r := environmentResource{environmentService: service}
		s := schemaFor(t, r)
		raw := environmentValue(t, s, template, map[string]any{"isolated": true})

		resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
		r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: raw}, Plan: tfsdk.Plan{Schema: s, Raw: raw}}, resp)

		require.True(t, resp.Diagnostics.HasError())
		require.NotNil(t, service.created.EnvironmentCreateRequest.Isolated)
		assert.True(t, *service.created.EnvironmentCreateRequest.Isolated)
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), isolationRefusedMessage)
		assert.True(t, resp.State.Raw.IsNull())
	})

	t.Run("update_keeps_the_prior_state", func(t *testing.T) {
		t.Parallel()

		prior := newIsolationTestEnvironment(t, false, nil)
		service := &isolationEnvironmentService{err: refused}
		r := environmentResource{environmentService: service}
		s := schemaFor(t, r)
		stateRaw := environmentValue(t, s, prior, map[string]any{"id": prior.ID.String(), "isolated": false, "on_demand_preview": false})
		planRaw := environmentValue(t, s, prior, map[string]any{"id": prior.ID.String(), "isolated": true, "on_demand_preview": false})

		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Update(ctx, resource.UpdateRequest{
			Config: tfsdk.Config{Schema: s, Raw: planRaw},
			Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
			State:  tfsdk.State{Schema: s, Raw: stateRaw},
		}, resp)

		require.True(t, resp.Diagnostics.HasError())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), isolationRefusedMessage)
		require.NotNil(t, service.updated.EnvironmentUpdateRequest.Isolated)
		assert.True(t, *service.updated.EnvironmentUpdateRequest.Isolated)
		assert.True(t, resp.State.Raw.Equal(stateRaw), "the state keeps isolated = false")
	})
}

func TestEnvironmentResource_CreateSendsTheConfiguredIsolated(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	for _, isolated := range []bool{true, false} {
		t.Run(fmt.Sprintf("isolated_%t", isolated), func(t *testing.T) {
			t.Parallel()

			env := newIsolationTestEnvironment(t, isolated, nil)
			service := &isolationEnvironmentService{env: env}
			r := environmentResource{environmentService: service}
			s := schemaFor(t, r)
			raw := environmentValue(t, s, env, map[string]any{"isolated": isolated})

			resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
			r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: raw}, Plan: tfsdk.Plan{Schema: s, Raw: raw}}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			require.NotNil(t, service.created.EnvironmentCreateRequest.Isolated)
			assert.Equal(t, isolated, *service.created.EnvironmentCreateRequest.Isolated)
			var state types.Bool
			require.False(t, resp.State.GetAttribute(ctx, path.Root("isolated"), &state).HasError())
			assert.Equal(t, types.BoolValue(isolated), state)
		})
	}
}

// Update writes the config value: an omitted isolated plans the prior value, which must not be
// written, so the service gets nil and Qovery keeps what it holds.
func TestEnvironmentResource_UpdateSendsTheConfigValue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	testCases := []struct {
		TestName string
		Config   any
		Prior    bool
		Planned  bool
		Expected *bool
	}{
		{TestName: "omitted_keeps_prior_true", Config: nil, Prior: true, Planned: true},
		{TestName: "omitted_keeps_prior_false", Config: nil, Prior: false, Planned: false},
		{TestName: "true_turns_isolation_on", Config: true, Prior: false, Planned: true, Expected: new(true)},
		{TestName: "false_turns_isolation_off", Config: false, Prior: true, Planned: false, Expected: new(false)},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			env := newIsolationTestEnvironment(t, tc.Planned, []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}})
			service := &isolationEnvironmentService{env: env}
			r := environmentResource{environmentService: service}
			s := schemaFor(t, r)
			identity := map[string]any{"id": env.ID.String(), "on_demand_preview": false}
			withIsolated := func(value any) map[string]any {
				attributes := map[string]any{"isolated": value}
				for name, v := range identity {
					attributes[name] = v
				}
				return attributes
			}
			stateRaw := environmentValue(t, s, env, withIsolated(tc.Prior))
			planRaw := environmentValue(t, s, env, withIsolated(tc.Planned))
			configAttributes := identity
			if tc.Config != nil {
				configAttributes = withIsolated(tc.Config)
			}
			configRaw := environmentValue(t, s, env, configAttributes)

			resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
			r.Update(ctx, resource.UpdateRequest{
				Config: tfsdk.Config{Schema: s, Raw: configRaw},
				Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
				State:  tfsdk.State{Schema: s, Raw: stateRaw},
			}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			assert.Equal(t, tc.Expected, service.updated.EnvironmentUpdateRequest.Isolated)
			assert.Nil(t, service.updated.EnvironmentUpdateRequest.IsolationOpenPorts, "qovery_environment keeps the ports qovery_environment_isolation_open_ports manages")
			var state types.Bool
			require.False(t, resp.State.GetAttribute(ctx, path.Root("isolated"), &state).HasError())
			assert.Equal(t, types.BoolValue(tc.Planned), state)
		})
	}
}

func TestEnvironmentResource_ReadTakesIsolatedFromTheAPI(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	serviceID := uuid.NewString()

	testCases := []struct {
		TestName    string
		Isolated    bool
		Ports       []environment.IsolationOpenPort
		PriorState  map[string]any
		ConfigValue types.Bool
	}{
		// A 1.17.1 state has no isolated: refresh records the API value and the plan keeps it.
		{TestName: "state_without_the_attribute_unset", Isolated: false, PriorState: map[string]any{}, ConfigValue: types.BoolNull()},
		{TestName: "state_without_the_attribute_isolated_unset", Isolated: true, PriorState: map[string]any{}, ConfigValue: types.BoolNull()},
		// A clone copies isolated and the ports of its source: an import reads both with no difference.
		{
			TestName:    "imported_clone_declared",
			Isolated:    true,
			Ports:       []environment.IsolationOpenPort{{ServiceID: serviceID, Port: 8080, Protocol: "TCP"}},
			ConfigValue: types.BoolValue(true),
		},
		{
			TestName:    "imported_clone_unset",
			Isolated:    true,
			Ports:       []environment.IsolationOpenPort{{ServiceID: serviceID, Port: 8080, Protocol: "TCP"}},
			ConfigValue: types.BoolNull(),
		},
		{TestName: "changed_outside_terraform_shows_on_refresh", Isolated: true, PriorState: map[string]any{"isolated": false}, ConfigValue: types.BoolValue(false)},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			env := newIsolationTestEnvironment(t, tc.Isolated, tc.Ports)
			r := environmentResource{environmentService: &isolationEnvironmentService{env: env}}
			s := schemaFor(t, r)

			var stateRaw tftypes.Value
			if tc.PriorState == nil {
				// An import holds the id alone.
				state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
				require.False(t, state.SetAttribute(ctx, path.Root("id"), env.ID.String()).HasError())
				stateRaw = state.Raw
			} else {
				prior := map[string]any{"id": env.ID.String()}
				for name, value := range tc.PriorState {
					prior[name] = value
				}
				stateRaw = environmentValue(t, s, env, prior)
			}

			resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
			r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			var refreshed types.Bool
			require.False(t, resp.State.GetAttribute(ctx, path.Root("isolated"), &refreshed).HasError())
			assert.Equal(t, types.BoolValue(tc.Isolated), refreshed)

			planned := planIsolated(t, existingEnvironment, tc.ConfigValue, refreshed)
			if tc.ConfigValue.IsNull() || tc.ConfigValue.Equal(refreshed) {
				assert.Equal(t, refreshed, planned, "the plan shows no difference")
			} else {
				assert.NotEqual(t, refreshed, planned, "the plan shows the change made outside Terraform")
			}
		})
	}
}

// The data source reads into a model of its own: a model field without a schema attribute fails
// only at runtime, so the read runs against the real schema.
func TestEnvironmentDataSource_ReadsIsolationAgainstItsSchema(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	serviceID := uuid.NewString()

	testCases := []struct {
		TestName string
		Isolated bool
		Ports    []environment.IsolationOpenPort
	}{
		{TestName: "not_isolated_no_ports", Isolated: false, Ports: []environment.IsolationOpenPort{}},
		{
			TestName: "isolated_with_ports",
			Isolated: true,
			Ports: []environment.IsolationOpenPort{
				{ServiceID: serviceID, Port: 8080, Protocol: "TCP"},
				{ServiceID: serviceID, Port: 5353, Protocol: "UDP"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			env := newIsolationTestEnvironment(t, tc.Isolated, tc.Ports)
			ds := environmentDataSource{environmentService: &isolationEnvironmentService{env: env}}
			schemaResp := &datasource.SchemaResponse{}
			ds.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
			require.False(t, schemaResp.Diagnostics.HasError())
			s := schemaResp.Schema

			config := tfsdk.Config{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
			state := tfsdk.State{Schema: s, Raw: config.Raw}
			require.False(t, state.SetAttribute(ctx, path.Root("id"), env.ID.String()).HasError())
			config.Raw = state.Raw

			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
			ds.Read(ctx, datasource.ReadRequest{Config: config}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			var got environmentDataSourceModel
			require.False(t, resp.State.Get(ctx, &got).HasError())
			assert.Equal(t, types.BoolValue(tc.Isolated), got.Isolated)

			expected := make([]attr.Value, 0, len(tc.Ports))
			for _, p := range tc.Ports {
				expected = append(expected, types.ObjectValueMust(isolationOpenPortObjectType.AttrTypes, map[string]attr.Value{
					"service_id": types.StringValue(p.ServiceID),
					"port":       types.Int64Value(int64(p.Port)),
					"protocol":   types.StringValue(p.Protocol),
				}))
			}
			assert.Equal(t, types.SetValueMust(isolationOpenPortObjectType, expected), got.IsolationOpenPorts)
		})
	}
}
