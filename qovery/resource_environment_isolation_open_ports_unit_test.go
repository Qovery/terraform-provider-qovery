//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	pkgerrors "github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// openPortsService answers with the environment and error it holds, and keeps what it receives.
type openPortsService struct {
	env      *environment.Environment
	err      error
	setPorts []environment.IsolationOpenPort
	setCalls int
	cleared  []string
}

func (f *openPortsService) Get(_ context.Context, _ string) (*environment.Environment, error) {
	return f.env, f.err
}

func (f *openPortsService) Set(_ context.Context, _ string, ports []environment.IsolationOpenPort) (*environment.Environment, error) {
	f.setCalls++
	f.setPorts = ports
	return f.env, f.err
}

func (f *openPortsService) Clear(_ context.Context, environmentID string) error {
	f.cleared = append(f.cleared, environmentID)
	return f.err
}

func openPortsEnvironment(t *testing.T, ports []environment.IsolationOpenPort) *environment.Environment {
	t.Helper()
	return newIsolationTestEnvironment(t, true, ports)
}

func openPortsValue(t *testing.T, s schema.Schema, environmentID string, id any, ports []environment.IsolationOpenPort) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	model := EnvironmentIsolationOpenPorts{
		Id:            types.StringUnknown(),
		EnvironmentId: types.StringValue(environmentID),
		Ports:         fromIsolationOpenPorts(ports),
	}
	if id != nil {
		model.Id = types.StringValue(id.(string))
	}
	require.False(t, state.Set(ctx, model).HasError())
	return state.Raw
}

func openPortsOf(t *testing.T, state tfsdk.State) []environment.IsolationOpenPort {
	t.Helper()
	var model EnvironmentIsolationOpenPorts
	require.False(t, state.Get(context.Background(), &model).HasError())
	ports, diags := toIsolationOpenPorts(context.Background(), model.Ports)
	require.False(t, diags.HasError())
	return ports
}

func TestEnvironmentIsolationOpenPortsSchema(t *testing.T) {
	t.Parallel()

	s := schemaFor(t, environmentIsolationOpenPortsResource{})

	id, ok := s.Attributes["id"].(schema.StringAttribute)
	require.True(t, ok)
	assert.True(t, id.Computed)
	assert.False(t, id.Optional)

	environmentID, ok := s.Attributes["environment_id"].(schema.StringAttribute)
	require.True(t, ok)
	assert.True(t, environmentID.Required)
	assert.Len(t, environmentID.PlanModifiers, 1, "changing the environment replaces the resource")
	assert.Len(t, environmentID.Validators, 1)

	// An unknown value doesn't replace: Terraform core then stops the apply when the value resolves
	// to another environment, and Update refuses the move.
	for name, tc := range map[string]struct {
		Plan    types.String
		Replace bool
	}{
		"unknown":   {Plan: types.StringUnknown(), Replace: false},
		"changed":   {Plan: types.StringValue(uuid.NewString()), Replace: true},
		"unchanged": {Plan: types.StringValue("11111111-1111-1111-1111-111111111111"), Replace: false},
	} {
		resp := &planmodifier.StringResponse{PlanValue: tc.Plan}
		for _, modifier := range environmentID.PlanModifiers {
			modifier.PlanModifyString(context.Background(), planmodifier.StringRequest{
				Path:        path.Root("environment_id"),
				State:       existingEnvironment,
				Plan:        tfsdk.Plan{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})},
				StateValue:  types.StringValue("11111111-1111-1111-1111-111111111111"),
				ConfigValue: tc.Plan,
				PlanValue:   tc.Plan,
			}, resp)
		}
		assert.Equal(t, tc.Replace, resp.RequiresReplace, name)
	}

	ports, ok := s.Attributes["ports"].(schema.SetNestedAttribute)
	require.True(t, ok)
	assert.True(t, ports.Required)
	assert.Empty(t, ports.Validators, "list sizes are q-core's rule")
	for _, name := range []string{"service_id", "port", "protocol"} {
		assert.True(t, ports.NestedObject.Attributes[name].IsRequired(), name)
	}
}

func TestEnvironmentIsolationOpenPortsValidators(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	ports := schemaFor(t, environmentIsolationOpenPortsResource{}).Attributes["ports"].(schema.SetNestedAttribute).NestedObject.Attributes

	validateString := func(name, value string) bool {
		var diags []string
		for _, v := range ports[name].(schema.StringAttribute).Validators {
			resp := &validator.StringResponse{}
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root(name), ConfigValue: types.StringValue(value)}, resp)
			if resp.Diagnostics.HasError() {
				diags = append(diags, resp.Diagnostics.Errors()[0].Detail())
			}
		}
		return len(diags) == 0
	}
	validatePort := func(value int64) bool {
		for _, v := range ports["port"].(schema.Int64Attribute).Validators {
			resp := &validator.Int64Response{}
			v.ValidateInt64(ctx, validator.Int64Request{Path: path.Root("port"), ConfigValue: types.Int64Value(value)}, resp)
			if resp.Diagnostics.HasError() {
				return false
			}
		}
		return true
	}

	for value, valid := range map[int64]bool{0: false, 1: true, 8080: true, 65535: true, 65536: false, -1: false} {
		assert.Equal(t, valid, validatePort(value), "port %d", value)
	}
	for value, valid := range map[string]bool{"TCP": true, "UDP": true, "tcp": false, "SCTP": false, "": false} {
		assert.Equal(t, valid, validateString("protocol", value), "protocol %q", value)
	}
	for value, valid := range map[string]bool{uuid.NewString(): true, "web": false} {
		assert.Equal(t, valid, validateString("service_id", value), "service_id %q", value)
	}
}

func TestEnvironmentIsolationOpenPortsResource_CreateAndUpdateRecordTheAPIList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	serviceID := uuid.NewString()
	planned := []environment.IsolationOpenPort{
		{ServiceID: serviceID, Port: 8080, Protocol: "TCP"},
		{ServiceID: serviceID, Port: 5353, Protocol: "UDP"},
	}

	for _, ports := range [][]environment.IsolationOpenPort{planned, {}} {
		env := openPortsEnvironment(t, ports)

		t.Run(fmt.Sprintf("create_%d_ports", len(ports)), func(t *testing.T) {
			service := &openPortsService{env: env}
			r := environmentIsolationOpenPortsResource{service: service}
			s := schemaFor(t, r)
			raw := openPortsValue(t, s, env.ID.String(), nil, ports)

			resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
			r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: raw}, Plan: tfsdk.Plan{Schema: s, Raw: raw}}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			require.NotNil(t, service.setPorts, "an empty set must reach Qovery as [], never as keep")
			assert.ElementsMatch(t, ports, service.setPorts)
			assert.ElementsMatch(t, ports, openPortsOf(t, resp.State))
			var id types.String
			require.False(t, resp.State.GetAttribute(ctx, path.Root("id"), &id).HasError())
			assert.Equal(t, env.ID.String(), id.ValueString(), "id is the environment id")
		})

		t.Run(fmt.Sprintf("update_%d_ports", len(ports)), func(t *testing.T) {
			service := &openPortsService{env: env}
			r := environmentIsolationOpenPortsResource{service: service}
			s := schemaFor(t, r)
			stateRaw := openPortsValue(t, s, env.ID.String(), env.ID.String(), []environment.IsolationOpenPort{{ServiceID: serviceID, Port: 9090, Protocol: "TCP"}})
			planRaw := openPortsValue(t, s, env.ID.String(), env.ID.String(), ports)

			resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
			r.Update(ctx, resource.UpdateRequest{
				Config: tfsdk.Config{Schema: s, Raw: planRaw},
				Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
				State:  tfsdk.State{Schema: s, Raw: stateRaw},
			}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			require.NotNil(t, service.setPorts)
			assert.ElementsMatch(t, ports, service.setPorts)
			assert.ElementsMatch(t, ports, openPortsOf(t, resp.State))
		})
	}
}

// A service deleted outside Terraform: Qovery leaves its port out. The apply fails with a message
// that names the service, and the state holds what Qovery kept.
func TestEnvironmentIsolationOpenPortsResource_DroppedPortFailsTheApply(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	kept := environment.IsolationOpenPort{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}
	deleted := environment.IsolationOpenPort{ServiceID: uuid.NewString(), Port: 9090, Protocol: "TCP"}
	planned := []environment.IsolationOpenPort{kept, deleted}
	env := openPortsEnvironment(t, []environment.IsolationOpenPort{kept})
	dropped := pkgerrors.Wrap(environment.DroppedIsolationOpenPortsError{Ports: []environment.IsolationOpenPort{deleted}}, environment.ErrFailedToSetIsolationOpenPorts.Error())

	assertDropped := func(t *testing.T, detail string) {
		t.Helper()
		assert.Contains(t, detail, deleted.ServiceID)
		assert.Contains(t, detail, "Remove these entries from `ports`")
		assert.NotContains(t, detail, "inconsistent result")
	}

	t.Run("create", func(t *testing.T) {
		t.Parallel()
		r := environmentIsolationOpenPortsResource{service: &openPortsService{env: env, err: dropped}}
		s := schemaFor(t, r)
		raw := openPortsValue(t, s, env.ID.String(), nil, planned)

		resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
		r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: raw}, Plan: tfsdk.Plan{Schema: s, Raw: raw}}, resp)

		require.Len(t, resp.Diagnostics.Errors(), 1)
		assertDropped(t, resp.Diagnostics.Errors()[0].Detail())
		assert.Equal(t, []environment.IsolationOpenPort{kept}, openPortsOf(t, resp.State), "the state tracks the port Qovery opened, so a destroy closes it")
	})

	t.Run("update", func(t *testing.T) {
		t.Parallel()
		r := environmentIsolationOpenPortsResource{service: &openPortsService{env: env, err: dropped}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, env.ID.String(), env.ID.String(), []environment.IsolationOpenPort{deleted})
		planRaw := openPortsValue(t, s, env.ID.String(), env.ID.String(), planned)

		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Update(ctx, resource.UpdateRequest{
			Config: tfsdk.Config{Schema: s, Raw: planRaw},
			Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
			State:  tfsdk.State{Schema: s, Raw: stateRaw},
		}, resp)

		require.Len(t, resp.Diagnostics.Errors(), 1)
		assertDropped(t, resp.Diagnostics.Errors()[0].Detail())
		assert.Equal(t, []environment.IsolationOpenPort{kept}, openPortsOf(t, resp.State))
	})
}

func TestEnvironmentIsolationOpenPortsResource_RefusedSetSavesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	refused := errors.New("failed to set the open ports of the environment: 400 Bad Request - isolation_open_ports: at most 10 entries")
	ports := []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}}
	envID := uuid.NewString()

	t.Run("create", func(t *testing.T) {
		t.Parallel()
		r := environmentIsolationOpenPortsResource{service: &openPortsService{err: refused}}
		s := schemaFor(t, r)
		raw := openPortsValue(t, s, envID, nil, ports)

		resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
		r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: raw}, Plan: tfsdk.Plan{Schema: s, Raw: raw}}, resp)

		require.True(t, resp.Diagnostics.HasError())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "at most 10 entries")
		assert.True(t, resp.State.Raw.IsNull())
	})

	t.Run("update", func(t *testing.T) {
		t.Parallel()
		r := environmentIsolationOpenPortsResource{service: &openPortsService{err: refused}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, envID, envID, []environment.IsolationOpenPort{})
		planRaw := openPortsValue(t, s, envID, envID, ports)

		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Update(ctx, resource.UpdateRequest{
			Config: tfsdk.Config{Schema: s, Raw: planRaw},
			Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
			State:  tfsdk.State{Schema: s, Raw: stateRaw},
		}, resp)

		require.True(t, resp.Diagnostics.HasError())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "at most 10 entries")
		assert.True(t, resp.State.Raw.Equal(stateRaw), "the prior state is kept")
	})
}

func TestEnvironmentIsolationOpenPortsResource_Read(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	serviceID := uuid.NewString()

	t.Run("change_outside_terraform_shows_on_refresh", func(t *testing.T) {
		t.Parallel()
		remote := []environment.IsolationOpenPort{{ServiceID: serviceID, Port: 5353, Protocol: "UDP"}}
		env := openPortsEnvironment(t, remote)
		r := environmentIsolationOpenPortsResource{service: &openPortsService{env: env}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, env.ID.String(), env.ID.String(), []environment.IsolationOpenPort{{ServiceID: serviceID, Port: 8080, Protocol: "TCP"}})

		resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.Equal(t, remote, openPortsOf(t, resp.State))
	})

	t.Run("cleared_outside_terraform_reads_an_empty_set", func(t *testing.T) {
		t.Parallel()
		env := openPortsEnvironment(t, []environment.IsolationOpenPort{})
		r := environmentIsolationOpenPortsResource{service: &openPortsService{env: env}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, env.ID.String(), env.ID.String(), []environment.IsolationOpenPort{{ServiceID: serviceID, Port: 8080, Protocol: "TCP"}})

		resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.False(t, resp.State.Raw.IsNull())
		assert.Empty(t, openPortsOf(t, resp.State))
	})

	t.Run("environment_gone_removes_the_resource", func(t *testing.T) {
		t.Parallel()
		envID := uuid.NewString()
		notFound := pkgerrors.Wrap(domainReadErrorWithStatus(http.StatusNotFound), environment.ErrFailedToGetIsolationOpenPorts.Error())
		r := environmentIsolationOpenPortsResource{service: &openPortsService{err: notFound}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, envID, envID, []environment.IsolationOpenPort{})

		resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.True(t, resp.State.Raw.IsNull())
	})

	// A 403 can be a token that lost access: dropping the resource would leave its ports open.
	t.Run("forbidden_keeps_the_resource", func(t *testing.T) {
		t.Parallel()
		envID := uuid.NewString()
		forbidden := pkgerrors.Wrap(domainReadErrorWithStatus(http.StatusForbidden), environment.ErrFailedToGetIsolationOpenPorts.Error())
		r := environmentIsolationOpenPortsResource{service: &openPortsService{err: forbidden}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, envID, envID, []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}})

		resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.True(t, resp.Diagnostics.HasError())
		assert.True(t, resp.State.Raw.Equal(stateRaw))
	})

	t.Run("other_error_fails", func(t *testing.T) {
		t.Parallel()
		envID := uuid.NewString()
		r := environmentIsolationOpenPortsResource{service: &openPortsService{err: errors.New("500 Internal Server Error")}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, envID, envID, []environment.IsolationOpenPort{})

		resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.True(t, resp.Diagnostics.HasError())
		assert.False(t, resp.State.Raw.IsNull())
	})
}

func TestEnvironmentIsolationOpenPortsResource_Delete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	envID := uuid.NewString()
	ports := []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}}

	t.Run("clears_and_removes", func(t *testing.T) {
		t.Parallel()
		service := &openPortsService{}
		r := environmentIsolationOpenPortsResource{service: service}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, envID, envID, ports)

		resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.Equal(t, []string{envID}, service.cleared)
		assert.Zero(t, service.setCalls)
		assert.True(t, resp.State.Raw.IsNull())
	})

	t.Run("refused_clear_keeps_the_resource", func(t *testing.T) {
		t.Parallel()
		r := environmentIsolationOpenPortsResource{service: &openPortsService{err: errors.New("403 Forbidden")}}
		s := schemaFor(t, r)
		stateRaw := openPortsValue(t, s, envID, envID, ports)

		resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
		r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
		require.True(t, resp.Diagnostics.HasError())
		assert.True(t, resp.State.Raw.Equal(stateRaw), "no port stays open behind a removed resource")
	})
}

func TestEnvironmentIsolationOpenPortsResource_ImportByEnvironmentID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	remote := []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}}
	env := openPortsEnvironment(t, remote)
	r := environmentIsolationOpenPortsResource{service: &openPortsService{env: env}}
	s := schemaFor(t, r)

	importResp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: env.ID.String()}, importResp)
	require.False(t, importResp.Diagnostics.HasError(), "%v", importResp.Diagnostics)

	readResp := &resource.ReadResponse{State: importResp.State}
	r.Read(ctx, resource.ReadRequest{State: importResp.State}, readResp)
	require.False(t, readResp.Diagnostics.HasError(), "%v", readResp.Diagnostics)

	var model EnvironmentIsolationOpenPorts
	require.False(t, readResp.State.Get(ctx, &model).HasError())
	assert.Equal(t, env.ID.String(), model.Id.ValueString())
	assert.Equal(t, env.ID.String(), model.EnvironmentId.ValueString())
	assert.Equal(t, remote, openPortsOf(t, readResp.State), "import records the remote list")
}

// An environment_id unknown at plan time that resolves to another environment reaches Update: it
// refuses the move before any write, naming both environments.
func TestEnvironmentIsolationOpenPortsResource_UpdateRefusesAnotherEnvironment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ports := []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}}
	previousID := uuid.NewString()
	next := openPortsEnvironment(t, ports)
	service := &openPortsService{env: next}
	r := environmentIsolationOpenPortsResource{service: service}
	s := schemaFor(t, r)
	stateRaw := openPortsValue(t, s, previousID, previousID, ports)
	planRaw := openPortsValue(t, s, next.ID.String(), previousID, ports)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
	r.Update(ctx, resource.UpdateRequest{
		Config: tfsdk.Config{Schema: s, Raw: planRaw},
		Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
		State:  tfsdk.State{Schema: s, Raw: stateRaw},
	}, resp)

	require.Len(t, resp.Diagnostics.Errors(), 1)
	detail := resp.Diagnostics.Errors()[0].Detail()
	assert.Contains(t, detail, previousID)
	assert.Contains(t, detail, next.ID.String())
	assert.Zero(t, service.setCalls, "nothing is written")
	assert.Empty(t, service.cleared)
	assert.True(t, resp.State.Raw.Equal(stateRaw), "the prior state is kept")
}

type openPortsTestProvider struct {
	service environment.IsolationOpenPortsService
}

func (p openPortsTestProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "qovery"
}
func (p openPortsTestProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {
}
func (p openPortsTestProvider) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {
}
func (p openPortsTestProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource {
		return &environmentIsolationOpenPortsResource{service: p.service}
	}}
}
func (p openPortsTestProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}

// Through the framework's server: an Update that fails before Qovery answers returns the prior
// state, never the planned ports.
func TestEnvironmentIsolationOpenPortsResource_FailedUpdateKeepsThePriorPortsThroughTheFramework(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	envID := uuid.NewString()
	prior := []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}}
	planned := append([]environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 9090, Protocol: "TCP"}}, prior...)

	server, err := providerserver.NewProtocol6WithError(openPortsTestProvider{service: &openPortsService{err: errors.New("500 Internal Server Error")}})()
	require.NoError(t, err)
	s := schemaFor(t, environmentIsolationOpenPortsResource{})
	objectType := s.Type().TerraformType(ctx)
	dynamic := func(v tftypes.Value) *tfprotov6.DynamicValue {
		d, err := tfprotov6.NewDynamicValue(objectType, v)
		require.NoError(t, err)
		return &d
	}
	priorRaw := openPortsValue(t, s, envID, envID, prior)
	plannedRaw := openPortsValue(t, s, envID, envID, planned)

	resp, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName:     "qovery_environment_isolation_open_ports",
		PriorState:   dynamic(priorRaw),
		PlannedState: dynamic(plannedRaw),
		Config:       dynamic(plannedRaw),
	})
	require.NoError(t, err)
	require.NotEmpty(t, resp.Diagnostics)
	assert.Contains(t, resp.Diagnostics[0].Detail, "500 Internal Server Error")

	newState, err := resp.NewState.Unmarshal(objectType)
	require.NoError(t, err)
	assert.True(t, newState.Equal(priorRaw), "the state keeps the prior ports")
}

func TestEnvironmentIsolationOpenPortsResource_ImportRefusesAPreviewEnvironment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := openPortsEnvironment(t, nil)
	env.Mode = environment.ModePreview
	r := environmentIsolationOpenPortsResource{service: &openPortsService{env: env}}
	s := schemaFor(t, r)

	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: env.ID.String()}, resp)

	require.Len(t, resp.Diagnostics.Errors(), 1)
	assert.Equal(t, environment.ErrPreviewEnvironmentOpenPortsImport.Error(), resp.Diagnostics.Errors()[0].Detail())
	assert.True(t, resp.State.Raw.IsNull(), "nothing is imported")
}

// Through the framework's server: a planned port that Qovery drops fails the create with a
// diagnostic naming the entry, and the new state holds what Qovery kept.
func TestEnvironmentIsolationOpenPortsResource_DroppedPortThroughTheFramework(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	kept := environment.IsolationOpenPort{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}
	deleted := environment.IsolationOpenPort{ServiceID: uuid.NewString(), Port: 9090, Protocol: "TCP"}
	env := openPortsEnvironment(t, []environment.IsolationOpenPort{kept})
	dropped := pkgerrors.Wrap(environment.DroppedIsolationOpenPortsError{Ports: []environment.IsolationOpenPort{deleted}}, environment.ErrFailedToSetIsolationOpenPorts.Error())

	server, err := providerserver.NewProtocol6WithError(openPortsTestProvider{service: &openPortsService{env: env, err: dropped}})()
	require.NoError(t, err)
	s := schemaFor(t, environmentIsolationOpenPortsResource{})
	objectType := s.Type().TerraformType(ctx)
	dynamic := func(v tftypes.Value) *tfprotov6.DynamicValue {
		d, err := tfprotov6.NewDynamicValue(objectType, v)
		require.NoError(t, err)
		return &d
	}
	planned := openPortsValue(t, s, env.ID.String(), nil, []environment.IsolationOpenPort{kept, deleted})

	resp, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName:     "qovery_environment_isolation_open_ports",
		PriorState:   dynamic(tftypes.NewValue(objectType, nil)),
		PlannedState: dynamic(planned),
		Config:       dynamic(planned),
	})
	require.NoError(t, err)
	require.Len(t, resp.Diagnostics, 1)
	assert.Contains(t, resp.Diagnostics[0].Detail, deleted.ServiceID)
	assert.Contains(t, resp.Diagnostics[0].Detail, "Remove these entries from `ports`")
	assert.NotContains(t, resp.Diagnostics[0].Summary+resp.Diagnostics[0].Detail, "inconsistent")

	newState, err := resp.NewState.Unmarshal(objectType)
	require.NoError(t, err)
	assert.Equal(t, []environment.IsolationOpenPort{kept}, openPortsOf(t, tfsdk.State{Schema: s, Raw: newState}))
}
