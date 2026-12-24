//go:build unit && !integration

package qovery

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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

// allowedTrafficSourcesService answers with what it holds, and keeps what it receives.
type allowedTrafficSourcesService struct {
	list     *environment.AllowedTrafficSources
	getErr   error
	write    environment.AllowedTrafficSourcesWrite
	writeErr error

	created [][]environment.AllowedTrafficSource
	set     [][]environment.AllowedTrafficSource
	cleared []string
}

func (f *allowedTrafficSourcesService) Get(_ context.Context, _ string) (*environment.AllowedTrafficSources, error) {
	return f.list, f.getErr
}

func (f *allowedTrafficSourcesService) Create(_ context.Context, _ string, sources []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error) {
	f.created = append(f.created, sources)
	return f.write, f.writeErr
}

func (f *allowedTrafficSourcesService) Set(_ context.Context, _ string, sources []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error) {
	f.set = append(f.set, sources)
	return f.write, f.writeErr
}

func (f *allowedTrafficSourcesService) Clear(_ context.Context, environmentID string) (environment.AllowedTrafficSourcesWrite, error) {
	f.cleared = append(f.cleared, environmentID)
	return f.write, f.writeErr
}

func written(sources ...environment.AllowedTrafficSource) environment.AllowedTrafficSourcesWrite {
	return environment.AllowedTrafficSourcesWrite{Recorded: &environment.AllowedTrafficSources{Sources: sources, Isolated: true}}
}

func trafficSource(kind string) environment.AllowedTrafficSource {
	return environment.AllowedTrafficSource{Kind: kind, ID: uuid.NewString()}
}

// allowedTrafficSourcesValue builds a value of the resource. A nil id is unknown, as in a create plan.
func allowedTrafficSourcesValue(t *testing.T, s schema.Schema, environmentID types.String, id any, sources []environment.AllowedTrafficSource) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	model := EnvironmentIsolationAllowedTrafficSources{
		Id:            types.StringUnknown(),
		EnvironmentId: environmentID,
		Sources:       fromAllowedTrafficSources(sources),
	}
	if id != nil {
		model.Id = types.StringValue(id.(string))
	}
	require.False(t, plan.Set(ctx, model).HasError())
	return plan.Raw
}

func allowedTrafficSourcesOf(t *testing.T, state tfsdk.State) []environment.AllowedTrafficSource {
	t.Helper()
	var model EnvironmentIsolationAllowedTrafficSources
	require.False(t, state.Get(context.Background(), &model).HasError())
	sources, diags := toAllowedTrafficSources(context.Background(), model.Sources)
	require.False(t, diags.HasError())
	return sources
}

func emptyState(s schema.Schema) tfsdk.State {
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
}

func runAllowedTrafficSourcesCreate(t *testing.T, r environmentIsolationAllowedTrafficSourcesResource, environmentID string, sources []environment.AllowedTrafficSource) *resource.CreateResponse {
	t.Helper()
	s := schemaFor(t, r)
	raw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), nil, sources)
	resp := &resource.CreateResponse{State: emptyState(s)}
	r.Create(context.Background(), resource.CreateRequest{Config: tfsdk.Config{Schema: s, Raw: raw}, Plan: tfsdk.Plan{Schema: s, Raw: raw}}, resp)
	return resp
}

func runAllowedTrafficSourcesUpdate(t *testing.T, r environmentIsolationAllowedTrafficSourcesResource, environmentID string, prior, planned []environment.AllowedTrafficSource) (*resource.UpdateResponse, tftypes.Value) {
	t.Helper()
	s := schemaFor(t, r)
	stateRaw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), environmentID, prior)
	planRaw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), environmentID, planned)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
	r.Update(context.Background(), resource.UpdateRequest{
		Config: tfsdk.Config{Schema: s, Raw: planRaw},
		Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
		State:  tfsdk.State{Schema: s, Raw: stateRaw},
	}, resp)
	return resp, stateRaw
}

func runAllowedTrafficSourcesRead(t *testing.T, r environmentIsolationAllowedTrafficSourcesResource, environmentID string, prior []environment.AllowedTrafficSource) (*resource.ReadResponse, tftypes.Value) {
	t.Helper()
	s := schemaFor(t, r)
	stateRaw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), environmentID, prior)
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
	r.Read(context.Background(), resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
	return resp, stateRaw
}

func runAllowedTrafficSourcesDelete(t *testing.T, r environmentIsolationAllowedTrafficSourcesResource, environmentID string, prior []environment.AllowedTrafficSource) (*resource.DeleteResponse, tftypes.Value) {
	t.Helper()
	s := schemaFor(t, r)
	stateRaw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), environmentID, prior)
	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
	r.Delete(context.Background(), resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: stateRaw}}, resp)
	return resp, stateRaw
}

func forbiddenError(reason string) error {
	return pkgerrors.Wrap(environment.AllowedTrafficSourcesForbiddenError{
		EnvironmentID: uuid.NewString(),
		Reason:        reason,
		Message:       "Refused.",
		RequestID:     "req-42",
	}, environment.ErrFailedToGetAllowedTrafficSources.Error())
}

func TestEnvironmentIsolationAllowedTrafficSourcesSchema(t *testing.T) {
	t.Parallel()

	s := schemaFor(t, environmentIsolationAllowedTrafficSourcesResource{})

	id, ok := s.Attributes["id"].(schema.StringAttribute)
	require.True(t, ok)
	assert.True(t, id.Computed)
	assert.False(t, id.Optional)

	environmentID, ok := s.Attributes["environment_id"].(schema.StringAttribute)
	require.True(t, ok)
	assert.True(t, environmentID.Required)
	assert.Len(t, environmentID.PlanModifiers, 1, "changing the environment replaces the resource")
	assert.Len(t, environmentID.Validators, 1)

	sources, ok := s.Attributes["sources"].(schema.SetNestedAttribute)
	require.True(t, ok)
	assert.True(t, sources.Required)
	assert.Len(t, sources.NestedObject.Attributes, 2, "the state holds only kind and id")
	for _, name := range []string{"kind", "id"} {
		assert.True(t, sources.NestedObject.Attributes[name].IsRequired(), name)
		assert.False(t, sources.NestedObject.Attributes[name].IsSensitive(), name)
	}
}

func TestEnvironmentIsolationAllowedTrafficSourcesValidators(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := schemaFor(t, environmentIsolationAllowedTrafficSourcesResource{})
	sources := s.Attributes["sources"].(schema.SetNestedAttribute)

	validateSize := func(n int) []string {
		elements := make([]attr.Value, 0, n)
		for range n {
			elements = append(elements, allowedTrafficSourceValue(trafficSource("PROJECT")))
		}
		var details []string
		for _, v := range sources.Validators {
			resp := &validator.SetResponse{}
			v.ValidateSet(ctx, validator.SetRequest{Path: path.Root("sources"), ConfigValue: types.SetValueMust(allowedTrafficSourceObjectType, elements)}, resp)
			for _, d := range resp.Diagnostics.Errors() {
				details = append(details, d.Detail())
			}
		}
		return details
	}
	assert.Empty(t, validateSize(0), "[] pins the list empty")
	assert.Empty(t, validateSize(50))
	tooMany := validateSize(51)
	require.Len(t, tooMany, 1)
	assert.Contains(t, tooMany[0], "50", "the limit")
	assert.Contains(t, tooMany[0], "51", "the count")

	validateString := func(name, value string) bool {
		for _, v := range sources.NestedObject.Attributes[name].(schema.StringAttribute).Validators {
			resp := &validator.StringResponse{}
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root(name), ConfigValue: types.StringValue(value)}, resp)
			if resp.Diagnostics.HasError() {
				return false
			}
		}
		return true
	}
	for value, valid := range map[string]bool{"ENVIRONMENT": true, "PROJECT": true, "project": false, "CLUSTER": false, "": false} {
		assert.Equal(t, valid, validateString("kind", value), "kind %q", value)
	}
	for value, valid := range map[string]bool{uuid.NewString(): true, "staging": false} {
		assert.Equal(t, valid, validateString("id", value), "id %q", value)
	}
}

func TestEnvironmentIsolationAllowedTrafficSources_ValidateConfigRefusesTheEnvironmentItself(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := environmentIsolationAllowedTrafficSourcesResource{}
	s := schemaFor(t, r)
	environmentID := uuid.NewString()
	itself := environment.AllowedTrafficSource{Kind: "ENVIRONMENT", ID: environmentID}

	validate := func(envID types.String, sources ...environment.AllowedTrafficSource) diag.Diagnostics {
		resp := &resource.ValidateConfigResponse{}
		r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: s, Raw: allowedTrafficSourcesValue(t, s, envID, nil, sources)}}, resp)
		return resp.Diagnostics
	}

	diags := validate(types.StringValue(environmentID), trafficSource("PROJECT"), itself)
	require.Len(t, diags.Errors(), 1)
	assert.Contains(t, diags.Errors()[0].Detail(), environmentID)
	withPath, ok := diags.Errors()[0].(diag.DiagnosticWithPath)
	require.True(t, ok)
	assert.True(t, withPath.Path().Equal(path.Root("sources").AtSetValue(allowedTrafficSourceValue(itself))), "the error points at the entry")

	assert.False(t, validate(types.StringUnknown(), itself).HasError(), "an id known only at apply reaches Qovery")
	assert.False(t, validate(types.StringValue(environmentID), environment.AllowedTrafficSource{Kind: "PROJECT", ID: environmentID}).HasError())
	assert.False(t, validate(types.StringValue(environmentID)).HasError())
}

func TestEnvironmentIsolationAllowedTrafficSources_CreateAndUpdateRecordTheResponse(t *testing.T) {
	t.Parallel()
	environmentID := uuid.NewString()
	hidden := trafficSource("ENVIRONMENT")
	planned := []environment.AllowedTrafficSource{hidden, trafficSource("PROJECT")}

	for _, sources := range [][]environment.AllowedTrafficSource{planned, {}} {
		t.Run("create", func(t *testing.T) {
			t.Parallel()
			service := &allowedTrafficSourcesService{write: written(sources...)}
			resp := runAllowedTrafficSourcesCreate(t, environmentIsolationAllowedTrafficSourcesResource{service: service}, environmentID, sources)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			require.Len(t, service.created, 1)
			require.NotNil(t, service.created[0], "an empty set must reach Qovery as [], never as keep")
			assert.ElementsMatch(t, sources, service.created[0])
			assert.ElementsMatch(t, sources, allowedTrafficSourcesOf(t, resp.State))
			var id types.String
			require.False(t, resp.State.GetAttribute(context.Background(), path.Root("id"), &id).HasError())
			assert.Equal(t, environmentID, id.ValueString(), "id is the environment id")
		})

		t.Run("update", func(t *testing.T) {
			t.Parallel()
			service := &allowedTrafficSourcesService{write: written(sources...)}
			resp, _ := runAllowedTrafficSourcesUpdate(t, environmentIsolationAllowedTrafficSourcesResource{service: service}, environmentID, []environment.AllowedTrafficSource{hidden}, sources)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			require.Len(t, service.set, 1)
			assert.ElementsMatch(t, sources, service.set[0])
			assert.ElementsMatch(t, sources, allowedTrafficSourcesOf(t, resp.State))
		})
	}
}

func TestEnvironmentIsolationAllowedTrafficSources_WarningsAreShown(t *testing.T) {
	t.Parallel()
	write := written()
	write.Warnings = []string{"These sources were removed and keep access until its next deploy or restart"}

	resp := runAllowedTrafficSourcesCreate(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{write: write}}, uuid.NewString(), nil)
	require.False(t, resp.Diagnostics.HasError())
	require.Len(t, resp.Diagnostics.Warnings(), 1)
	assert.Equal(t, write.Warnings[0], resp.Diagnostics.Warnings()[0].Detail())

	deleteResp, _ := runAllowedTrafficSourcesDelete(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{write: write}}, uuid.NewString(), nil)
	require.False(t, deleteResp.Diagnostics.HasError())
	assert.Len(t, deleteResp.Diagnostics.Warnings(), 1)
}

func TestEnvironmentIsolationAllowedTrafficSources_RefusedWriteSavesNothing(t *testing.T) {
	t.Parallel()
	environmentID := uuid.NewString()
	planned := []environment.AllowedTrafficSource{trafficSource("PROJECT")}
	refused := pkgerrors.Wrap(environment.AllowedTrafficSourcesRefusedError{Detail: "Malformed request"}, environment.ErrFailedToSetAllowedTrafficSources.Error())

	t.Run("create_records_nothing", func(t *testing.T) {
		t.Parallel()
		resp := runAllowedTrafficSourcesCreate(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{writeErr: refused}}, environmentID, planned)
		require.True(t, resp.Diagnostics.HasError())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "Malformed request")
		assert.True(t, resp.State.Raw.IsNull())
	})

	t.Run("update_keeps_the_prior_state", func(t *testing.T) {
		t.Parallel()
		resp, prior := runAllowedTrafficSourcesUpdate(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{writeErr: refused}}, environmentID, nil, planned)
		require.True(t, resp.Diagnostics.HasError())
		assert.True(t, resp.State.Raw.Equal(prior), "the plan is never copied into the state")
	})
}

// A set has no order: each refusal lands on the planned entry of the same kind and id, whatever
// Qovery's index says.
func TestEnvironmentIsolationAllowedTrafficSources_RefusalsMatchedByKindAndID(t *testing.T) {
	t.Parallel()
	other, refusedEntry := trafficSource("ENVIRONMENT"), trafficSource("ENVIRONMENT")
	refused := pkgerrors.Wrap(environment.AllowedTrafficSourcesRefusedError{Refusals: []environment.AllowedTrafficSourceRefusal{
		{Code: "DIFFERENT_CLUSTER", Kind: refusedEntry.Kind, ID: refusedEntry.ID, Message: "The environment is on another cluster"},
		{Code: "NOT_AVAILABLE_YET", Message: "Adding allowed traffic sources isn't available yet"},
	}}, environment.ErrFailedToCreateAllowedTrafficSources.Error())

	resp := runAllowedTrafficSourcesCreate(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{writeErr: refused}}, uuid.NewString(), []environment.AllowedTrafficSource{other, refusedEntry})

	errs := resp.Diagnostics.Errors()
	require.Len(t, errs, 2, "one diagnostic per refusal")
	entryDiag, ok := errs[0].(diag.DiagnosticWithPath)
	require.True(t, ok)
	assert.True(t, entryDiag.Path().Equal(path.Root("sources").AtSetValue(allowedTrafficSourceValue(refusedEntry))))
	assert.Equal(t, "ENVIRONMENT "+refusedEntry.ID+": DIFFERENT_CLUSTER: The environment is on another cluster", entryDiag.Detail())

	_, whole := errs[1].(diag.DiagnosticWithPath)
	assert.False(t, whole, "a refusal of the whole request names no entry")
	assert.Contains(t, errs[1].Detail(), "Nothing was saved, the removals included.")
	assert.True(t, resp.State.Raw.IsNull())
}

// A response that lacks a planned entry: the state records it, and the apply fails.
func TestEnvironmentIsolationAllowedTrafficSources_ResponseThatDiffersIsRecordedAndFails(t *testing.T) {
	t.Parallel()
	kept, deleted := trafficSource("PROJECT"), trafficSource("ENVIRONMENT")
	mismatch := pkgerrors.Wrap(environment.AllowedTrafficSourcesMismatchError{Missing: []environment.AllowedTrafficSource{deleted}}, environment.ErrFailedToSetAllowedTrafficSources.Error())
	service := &allowedTrafficSourcesService{write: written(kept), writeErr: mismatch}

	resp, _ := runAllowedTrafficSourcesUpdate(t, environmentIsolationAllowedTrafficSourcesResource{service: service}, uuid.NewString(), nil, []environment.AllowedTrafficSource{kept, deleted})
	require.Len(t, resp.Diagnostics.Errors(), 1)
	assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "ENVIRONMENT "+deleted.ID)
	assert.Equal(t, []environment.AllowedTrafficSource{kept}, allowedTrafficSourcesOf(t, resp.State))
}

func TestEnvironmentIsolationAllowedTrafficSources_Read(t *testing.T) {
	t.Parallel()
	environmentID := uuid.NewString()
	hidden := trafficSource("ENVIRONMENT")

	t.Run("hidden_entry_kept_with_no_diff", func(t *testing.T) {
		t.Parallel()
		list := &environment.AllowedTrafficSources{Sources: []environment.AllowedTrafficSource{hidden}}
		resp, prior := runAllowedTrafficSourcesRead(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{list: list}}, environmentID, list.Sources)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.True(t, resp.State.Raw.Equal(prior))
	})

	t.Run("change_outside_terraform_shows_on_refresh", func(t *testing.T) {
		t.Parallel()
		remote := []environment.AllowedTrafficSource{trafficSource("PROJECT")}
		resp, _ := runAllowedTrafficSourcesRead(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{list: &environment.AllowedTrafficSources{Sources: remote}}}, environmentID, []environment.AllowedTrafficSource{hidden})
		require.False(t, resp.Diagnostics.HasError())
		assert.Equal(t, remote, allowedTrafficSourcesOf(t, resp.State))
	})

	t.Run("unknown_kind_shows_as_a_diff", func(t *testing.T) {
		t.Parallel()
		remote := []environment.AllowedTrafficSource{{Kind: "CLUSTER", ID: uuid.NewString()}}
		resp, _ := runAllowedTrafficSourcesRead(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{list: &environment.AllowedTrafficSources{Sources: remote}}}, environmentID, nil)
		require.False(t, resp.Diagnostics.HasError())
		assert.Equal(t, remote, allowedTrafficSourcesOf(t, resp.State), "the entry is never skipped")
	})

	t.Run("environment_gone_removes_the_resource", func(t *testing.T) {
		t.Parallel()
		notFound := pkgerrors.Wrap(domainReadErrorWithStatus(http.StatusNotFound), environment.ErrFailedToGetAllowedTrafficSources.Error())
		resp, _ := runAllowedTrafficSourcesRead(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{getErr: notFound}}, environmentID, nil)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.True(t, resp.State.Raw.IsNull())
	})

	// A token used from outside its allowed ranges, or one that lost its role: the state stays, so
	// a later destroy can still clear the list.
	for name, reason := range map[string]string{"forbidden_ip_not_allowed": environment.ForbiddenReasonIPNotAllowed, "forbidden_role": ""} {
		t.Run(name+"_keeps_the_resource", func(t *testing.T) {
			t.Parallel()
			resp, prior := runAllowedTrafficSourcesRead(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{getErr: forbiddenError(reason)}}, environmentID, []environment.AllowedTrafficSource{hidden})
			require.Len(t, resp.Diagnostics.Errors(), 1)
			assert.True(t, resp.State.Raw.Equal(prior))
			detail := resp.Diagnostics.Errors()[0].Detail()
			if reason == environment.ForbiddenReasonIPNotAllowed {
				assert.Contains(t, detail, "can't be used from the caller's IP address")
				assert.NotContains(t, detail, "Manager")
			} else {
				assert.Contains(t, detail, "its role doesn't allow it")
			}
			assert.Contains(t, detail, "req-42")
		})
	}

	t.Run("other_error_keeps_the_resource", func(t *testing.T) {
		t.Parallel()
		resp, prior := runAllowedTrafficSourcesRead(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{getErr: errors.New("500 Internal Server Error")}}, environmentID, nil)
		require.True(t, resp.Diagnostics.HasError())
		assert.True(t, resp.State.Raw.Equal(prior))
	})
}

func TestEnvironmentIsolationAllowedTrafficSources_ForbiddenWrites(t *testing.T) {
	t.Parallel()
	environmentID := uuid.NewString()
	prior := []environment.AllowedTrafficSource{trafficSource("ENVIRONMENT")}

	for name, reason := range map[string]string{"ip_not_allowed": environment.ForbiddenReasonIPNotAllowed, "role": ""} {
		t.Run(name+"_create", func(t *testing.T) {
			t.Parallel()
			resp := runAllowedTrafficSourcesCreate(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{writeErr: forbiddenError(reason)}}, environmentID, prior)
			require.Len(t, resp.Diagnostics.Errors(), 1)
			assert.True(t, resp.State.Raw.IsNull())
		})

		t.Run(name+"_update", func(t *testing.T) {
			t.Parallel()
			resp, priorRaw := runAllowedTrafficSourcesUpdate(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{writeErr: forbiddenError(reason)}}, environmentID, prior, nil)
			require.Len(t, resp.Diagnostics.Errors(), 1)
			assert.True(t, resp.State.Raw.Equal(priorRaw))
		})

		t.Run(name+"_delete", func(t *testing.T) {
			t.Parallel()
			resp, priorRaw := runAllowedTrafficSourcesDelete(t, environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{writeErr: forbiddenError(reason)}}, environmentID, prior)
			require.Len(t, resp.Diagnostics.Errors(), 1)
			assert.True(t, resp.State.Raw.Equal(priorRaw), "no source stays allowed behind a removed resource")
		})
	}
}

func TestEnvironmentIsolationAllowedTrafficSources_DeleteClearsAndRemoves(t *testing.T) {
	t.Parallel()
	environmentID := uuid.NewString()
	service := &allowedTrafficSourcesService{}

	resp, _ := runAllowedTrafficSourcesDelete(t, environmentIsolationAllowedTrafficSourcesResource{service: service}, environmentID, []environment.AllowedTrafficSource{trafficSource("PROJECT")})
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	assert.Equal(t, []string{environmentID}, service.cleared)
	assert.Empty(t, service.set)
	assert.True(t, resp.State.Raw.IsNull())
}

// A clear whose outcome stays unknown, with entries left in Qovery: the resource stays, holding
// what Qovery answered, as the error says.
func TestEnvironmentIsolationAllowedTrafficSources_FailedDeleteRecordsQoverysList(t *testing.T) {
	t.Parallel()
	left := trafficSource("ENVIRONMENT")
	prior := []environment.AllowedTrafficSource{left, trafficSource("PROJECT")}
	mismatch := pkgerrors.Wrap(environment.AllowedTrafficSourcesMismatchError{Extra: []environment.AllowedTrafficSource{left}}, environment.ErrFailedToClearAllowedTrafficSources.Error())
	service := &allowedTrafficSourcesService{write: written(left), writeErr: mismatch}

	resp, _ := runAllowedTrafficSourcesDelete(t, environmentIsolationAllowedTrafficSourcesResource{service: service}, uuid.NewString(), prior)
	require.Len(t, resp.Diagnostics.Errors(), 1)
	assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "The state records Qovery's list")
	require.False(t, resp.State.Raw.IsNull(), "the resource stays")
	assert.Equal(t, []environment.AllowedTrafficSource{left}, allowedTrafficSourcesOf(t, resp.State))
}

// The configuration holds the canonical id: any other spelling uuid.Parse accepts would plan a
// replacement, whose destroy clears the list.
func TestEnvironmentIsolationAllowedTrafficSources_ImportStoresTheCanonicalEnvironmentID(t *testing.T) {
	t.Parallel()
	const canonical = "5f0c3a9e-b4d2-4c1e-a8f7-3e6b9d0c2a1f"

	for name, id := range map[string]string{
		"canonical": canonical,
		"uppercase": "5F0C3A9E-B4D2-4C1E-A8F7-3E6B9D0C2A1F",
		"no_dashes": "5f0c3a9eb4d24c1ea8f73e6b9d0c2a1f",
		"braces":    "{5f0c3a9e-b4d2-4c1e-a8f7-3e6b9d0c2a1f}",
		"urn":       "urn:uuid:5f0c3a9e-b4d2-4c1e-a8f7-3e6b9d0c2a1f",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			r := environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{list: &environment.AllowedTrafficSources{}}}
			s := schemaFor(t, r)

			resp := &resource.ImportStateResponse{State: emptyState(s)}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			var stateID, environmentID types.String
			require.False(t, resp.State.GetAttribute(ctx, path.Root("id"), &stateID).HasError())
			require.False(t, resp.State.GetAttribute(ctx, path.Root("environment_id"), &environmentID).HasError())
			assert.Equal(t, canonical, stateID.ValueString())
			assert.Equal(t, canonical, environmentID.ValueString())
		})
	}
}

func TestEnvironmentIsolationAllowedTrafficSources_ImportRefusesAnIDThatIsNoUUID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{}}
	s := schemaFor(t, r)

	resp := &resource.ImportStateResponse{State: emptyState(s)}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "staging"}, resp)
	require.Len(t, resp.Diagnostics.Errors(), 1)
	assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), `"staging" isn't the id of an environment`)
	assert.True(t, resp.State.Raw.IsNull(), "nothing is imported")
}

func TestEnvironmentIsolationAllowedTrafficSources_ImportByEnvironmentIDKeepsHiddenEntries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	environmentID := uuid.NewString()
	remote := []environment.AllowedTrafficSource{trafficSource("ENVIRONMENT"), trafficSource("PROJECT")}
	r := environmentIsolationAllowedTrafficSourcesResource{service: &allowedTrafficSourcesService{list: &environment.AllowedTrafficSources{Sources: remote}}}
	s := schemaFor(t, r)

	importResp := &resource.ImportStateResponse{State: emptyState(s)}
	r.ImportState(ctx, resource.ImportStateRequest{ID: environmentID}, importResp)
	require.False(t, importResp.Diagnostics.HasError(), "%v", importResp.Diagnostics)

	readResp := &resource.ReadResponse{State: importResp.State}
	r.Read(ctx, resource.ReadRequest{State: importResp.State}, readResp)
	require.False(t, readResp.Diagnostics.HasError(), "%v", readResp.Diagnostics)

	var model EnvironmentIsolationAllowedTrafficSources
	require.False(t, readResp.State.Get(ctx, &model).HasError())
	assert.Equal(t, environmentID, model.Id.ValueString())
	assert.Equal(t, environmentID, model.EnvironmentId.ValueString())
	assert.ElementsMatch(t, remote, allowedTrafficSourcesOf(t, readResp.State), "import records the remote list")
}

// An environment_id unknown at plan time that resolves to another environment reaches Update: it
// refuses the move before any write, naming both environments.
func TestEnvironmentIsolationAllowedTrafficSources_UpdateRefusesAnotherEnvironment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sources := []environment.AllowedTrafficSource{trafficSource("PROJECT")}
	previousID, nextID := uuid.NewString(), uuid.NewString()
	service := &allowedTrafficSourcesService{write: written(sources...)}
	r := environmentIsolationAllowedTrafficSourcesResource{service: service}
	s := schemaFor(t, r)
	stateRaw := allowedTrafficSourcesValue(t, s, types.StringValue(previousID), previousID, sources)
	planRaw := allowedTrafficSourcesValue(t, s, types.StringValue(nextID), previousID, sources)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: stateRaw}}
	r.Update(ctx, resource.UpdateRequest{
		Config: tfsdk.Config{Schema: s, Raw: planRaw},
		Plan:   tfsdk.Plan{Schema: s, Raw: planRaw},
		State:  tfsdk.State{Schema: s, Raw: stateRaw},
	}, resp)

	require.Len(t, resp.Diagnostics.Errors(), 1)
	detail := resp.Diagnostics.Errors()[0].Detail()
	assert.Contains(t, detail, previousID)
	assert.Contains(t, detail, nextID)
	assert.Empty(t, service.set, "nothing is written")
	assert.Empty(t, service.cleared)
	assert.True(t, resp.State.Raw.Equal(stateRaw))
}

type allowedTrafficSourcesTestProvider struct {
	service environment.AllowedTrafficSourcesService
}

func (p allowedTrafficSourcesTestProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "qovery"
}

func (p allowedTrafficSourcesTestProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {
}

func (p allowedTrafficSourcesTestProvider) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {
}

func (p allowedTrafficSourcesTestProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource {
		return &environmentIsolationAllowedTrafficSourcesResource{service: p.service}
	}}
}

func (p allowedTrafficSourcesTestProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}

// Through the framework's server: an Update whose outcome stays unknown returns the prior state,
// never the planned list.
func TestEnvironmentIsolationAllowedTrafficSources_FailedUpdateKeepsThePriorListThroughTheFramework(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	environmentID := uuid.NewString()
	prior := []environment.AllowedTrafficSource{trafficSource("ENVIRONMENT")}
	planned := append([]environment.AllowedTrafficSource{trafficSource("PROJECT")}, prior...)
	unknown := errors.New("the outcome of the write is unknown (500 Internal Server Error), and reading the list back failed")

	server, err := providerserver.NewProtocol6WithError(allowedTrafficSourcesTestProvider{service: &allowedTrafficSourcesService{writeErr: unknown}})()
	require.NoError(t, err)
	s := schemaFor(t, environmentIsolationAllowedTrafficSourcesResource{})
	objectType := s.Type().TerraformType(ctx)
	dynamic := func(v tftypes.Value) *tfprotov6.DynamicValue {
		d, err := tfprotov6.NewDynamicValue(objectType, v)
		require.NoError(t, err)
		return &d
	}
	priorRaw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), environmentID, prior)
	plannedRaw := allowedTrafficSourcesValue(t, s, types.StringValue(environmentID), environmentID, planned)

	resp, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName:     "qovery_environment_isolation_allowed_traffic_sources",
		PriorState:   dynamic(priorRaw),
		PlannedState: dynamic(plannedRaw),
		Config:       dynamic(plannedRaw),
	})
	require.NoError(t, err)
	require.NotEmpty(t, resp.Diagnostics)
	assert.Contains(t, resp.Diagnostics[0].Detail, "outcome of the write is unknown")

	newState, err := resp.NewState.Unmarshal(objectType)
	require.NoError(t, err)
	assert.True(t, newState.Equal(priorRaw), "the state keeps the prior list")
}
