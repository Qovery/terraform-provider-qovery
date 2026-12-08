//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func publicHTTPApplicationPort(publicPath, rewrite types.String) ApplicationPort {
	return ApplicationPort{
		Id:                 FromString("11111111-1111-1111-1111-111111111111"),
		Name:               FromString("api"),
		InternalPort:       FromInt64(8080),
		ExternalPort:       FromInt64(443),
		PubliclyAccessible: FromBool(true),
		Protocol:           FromString("HTTP"),
		IsDefault:          FromBool(true),
		PublicPath:         publicPath,
		PublicPathRewrite:  rewrite,
	}
}

// Regression: q-core rebuilds each port from the update request and resets an omitted path to
// "/", so the update must carry the planned path, which holds the stored one when the config
// omits it.
func TestApplicationPortUpdateRequestCarriesPublicPath(t *testing.T) {
	t.Parallel()

	req, err := publicHTTPApplicationPort(types.StringValue("/api"), types.StringValue("/")).toUpdateRequest()
	require.NoError(t, err)
	body, err := json.Marshal(req)
	require.NoError(t, err)

	assert.Contains(t, string(body), `"public_path":"/api"`)
	assert.Contains(t, string(body), `"public_path_rewrite":"/"`)
}

func TestApplicationPortCreateRequestPublicPath(t *testing.T) {
	t.Parallel()

	req, err := publicHTTPApplicationPort(types.StringValue("/api"), types.StringValue("/")).toCreateRequest()
	require.NoError(t, err)
	assert.Equal(t, "/api", req.GetPublicPath())
	assert.Equal(t, "/", req.GetPublicPathRewrite())

	// An empty rewrite removes it: none is sent.
	req, err = publicHTTPApplicationPort(types.StringValue("/api"), types.StringValue("")).toCreateRequest()
	require.NoError(t, err)
	assert.Nil(t, req.PublicPathRewrite)

	// An unknown value (a new port the plan could not resolve) is omitted: q-core picks its default.
	req, err = publicHTTPApplicationPort(types.StringUnknown(), types.StringNull()).toCreateRequest()
	require.NoError(t, err)
	assert.Nil(t, req.PublicPath)
	assert.Nil(t, req.PublicPathRewrite)
}

func TestContainerPortUpsertRequestCarriesPublicPath(t *testing.T) {
	t.Parallel()

	req := Port{
		Id:                 FromString("11111111-1111-1111-1111-111111111111"),
		Name:               FromString("api"),
		InternalPort:       FromInt64(8080),
		ExternalPort:       FromInt64(443),
		PubliclyAccessible: FromBool(true),
		Protocol:           FromString("HTTP"),
		IsDefault:          FromBool(true),
		PublicPath:         types.StringValue("/api"),
		PublicPathRewrite:  types.StringValue("/"),
	}.toUpsertRequest()

	require.NotNil(t, req.PublicPath)
	require.NotNil(t, req.PublicPathRewrite)
	assert.Equal(t, "/api", *req.PublicPath)
	assert.Equal(t, "/", *req.PublicPathRewrite)
}

func TestServicePortToApplicationPortReadsPublicPath(t *testing.T) {
	t.Parallel()

	got := servicePortToApplicationPort(qovery.ServicePort{
		Id:                 "id",
		InternalPort:       8080,
		Protocol:           qovery.PORTPROTOCOLENUM_HTTP,
		PubliclyAccessible: true,
		PublicPath:         new("/api"),
		PublicPathRewrite:  new("/"),
	})
	assert.Equal(t, types.StringValue("/api"), got.PublicPath)
	assert.Equal(t, types.StringValue("/"), got.PublicPathRewrite)

	got = servicePortToApplicationPort(qovery.ServicePort{Id: "id", InternalPort: 5432, Protocol: qovery.PORTPROTOCOLENUM_TCP})
	assert.True(t, got.PublicPath.IsNull())
	assert.True(t, got.PublicPathRewrite.IsNull())
}

// --- PortPublicPathFromState and PortPublicPathRewriteFromState ---

var testPublicPathPortAttrTypes = map[string]attr.Type{
	"name":                types.StringType,
	"internal_port":       types.Int64Type,
	"publicly_accessible": types.BoolType,
	"protocol":            types.StringType,
	"public_path":         types.StringType,
	"public_path_rewrite": types.StringType,
}

func testPublicPathPortsSchema() schema.Schema {
	return schema.Schema{Attributes: map[string]schema.Attribute{
		"ports": schema.ListNestedAttribute{
			Optional: true,
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"name":                schema.StringAttribute{Optional: true, Computed: true},
				"internal_port":       schema.Int64Attribute{Required: true},
				"publicly_accessible": schema.BoolAttribute{Required: true},
				"protocol":            schema.StringAttribute{Optional: true, Computed: true},
				"public_path":         schema.StringAttribute{Optional: true, Computed: true},
				"public_path_rewrite": schema.StringAttribute{Optional: true, Computed: true},
			}},
		},
	}}
}

type testPublicPathPort struct {
	name               types.String
	internalPort       int64
	publiclyAccessible attr.Value
	protocol           types.String
	publicPath         types.String
	rewrite            types.String
}

func (p testPublicPathPort) object() attr.Value {
	publiclyAccessible := p.publiclyAccessible
	if publiclyAccessible == nil {
		publiclyAccessible = types.BoolValue(true)
	}
	return types.ObjectValueMust(testPublicPathPortAttrTypes, map[string]attr.Value{
		"name":                p.name,
		"internal_port":       types.Int64Value(p.internalPort),
		"publicly_accessible": publiclyAccessible,
		"protocol":            p.protocol,
		"public_path":         p.publicPath,
		"public_path_rewrite": p.rewrite,
	})
}

func testPublicPathPorts(ports ...testPublicPathPort) types.List {
	elements := make([]attr.Value, 0, len(ports))
	for _, p := range ports {
		elements = append(elements, p.object())
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: testPublicPathPortAttrTypes}, elements)
}

func TestPortPublicPathFromState(t *testing.T) {
	t.Parallel()

	s := types.StringValue
	null := types.StringNull()
	http := s("HTTP")
	unknown := types.StringUnknown()

	// state: "api" (8080) serves /api with a rewrite, "web" (3000) serves /.
	state := testPublicPathPorts(
		testPublicPathPort{name: s("api"), internalPort: 8080, protocol: http, publicPath: s("/api"), rewrite: s("/")},
		testPublicPathPort{name: s("web"), internalPort: 3000, protocol: http, publicPath: s("/"), rewrite: null},
	)

	testCases := []struct {
		TestName      string
		Config        []testPublicPathPort
		State         types.List
		ExpectPath    types.String
		ExpectRewrite types.String
		DestroyPlan   bool
	}{
		{
			TestName:      "configured_values_are_kept",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: http, publicPath: s("/v2"), rewrite: s("/v1")}},
			State:         state,
			ExpectPath:    s("/v2"),
			ExpectRewrite: s("/v1"),
		},
		{
			TestName:      "omitted_values_keep_the_stored_ones",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    s("/api"),
			ExpectRewrite: s("/"),
		},
		{
			// Removing "api" moves "web" to index 0: it must not take the /api path of the port
			// that sat there.
			TestName:      "port_is_matched_by_name_not_index",
			Config:        []testPublicPathPort{{name: s("web"), internalPort: 3000, protocol: http, publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    s("/"),
			ExpectRewrite: null,
		},
		{
			TestName:      "omitted_name_matches_the_default_name",
			Config:        []testPublicPathPort{{name: null, internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State:         testPublicPathPorts(testPublicPathPort{name: s("p8080"), internalPort: 8080, protocol: http, publicPath: s("/api"), rewrite: null}),
			ExpectPath:    s("/api"),
			ExpectRewrite: null,
		},
		{
			TestName:      "renamed_port_falls_back_to_internal_port",
			Config:        []testPublicPathPort{{name: s("renamed"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    s("/api"),
			ExpectRewrite: s("/"),
		},
		{
			// A GRPC port added beside the HTTP port on 8080 must not take its path.
			TestName: "port_beside_one_on_the_same_internal_port_plans_the_default",
			Config: []testPublicPathPort{
				{name: s("grpc"), internalPort: 8080, protocol: s("GRPC"), publicPath: null, rewrite: null},
				{name: s("api"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null},
			},
			State:         state,
			ExpectPath:    s("/"),
			ExpectRewrite: null,
		},
		{
			TestName: "fallback_needs_a_single_unclaimed_port",
			Config:   []testPublicPathPort{{name: s("renamed"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State: testPublicPathPorts(
				testPublicPathPort{name: s("a"), internalPort: 8080, protocol: http, publicPath: s("/a"), rewrite: null},
				testPublicPathPort{name: s("b"), internalPort: 8080, protocol: http, publicPath: s("/b"), rewrite: null},
			),
			ExpectPath:    s("/"),
			ExpectRewrite: null,
		},
		{
			// "api" moves to 8081 under a name known only at apply: the new port on 8080 waits.
			TestName: "unknown_configured_name_defers_the_fallback",
			Config: []testPublicPathPort{
				{name: s("renamed"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null},
				{name: unknown, internalPort: 8081, protocol: http, publicPath: null, rewrite: null},
			},
			State:         testPublicPathPorts(testPublicPathPort{name: s("api"), internalPort: 8080, protocol: http, publicPath: s("/api"), rewrite: null}),
			ExpectPath:    unknown,
			ExpectRewrite: unknown,
		},
		{
			TestName:      "cleared_rewrite_is_kept",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State:         testPublicPathPorts(testPublicPathPort{name: s("api"), internalPort: 8080, protocol: http, publicPath: s("/api"), rewrite: s("")}),
			ExpectPath:    s("/api"),
			ExpectRewrite: s(""),
		},
		{
			TestName:      "new_port_plans_the_qovery_default",
			Config:        []testPublicPathPort{{name: s("new"), internalPort: 9000, protocol: http, publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    s("/"),
			ExpectRewrite: null,
		},
		{
			TestName:      "create_plans_the_qovery_default",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State:         types.ListNull(types.ObjectType{AttrTypes: testPublicPathPortAttrTypes}),
			ExpectPath:    s("/"),
			ExpectRewrite: null,
		},
		{
			TestName:      "port_made_private_has_no_path",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, publiclyAccessible: types.BoolValue(false), protocol: http, publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    null,
			ExpectRewrite: null,
		},
		{
			TestName:      "tcp_port_has_no_path",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: s("TCP"), publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    null,
			ExpectRewrite: null,
		},
		{
			TestName:      "unknown_protocol_plans_unknown",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: unknown, publicPath: null, rewrite: null}},
			State:         state,
			ExpectPath:    unknown,
			ExpectRewrite: unknown,
		},
		{
			TestName:      "destroy_is_left_alone",
			Config:        []testPublicPathPort{{name: s("api"), internalPort: 8080, protocol: http, publicPath: null, rewrite: null}},
			State:         state,
			DestroyPlan:   true,
			ExpectPath:    null,
			ExpectRewrite: null,
		},
	}

	sch := testPublicPathPortsSchema()
	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()

			configPorts := testPublicPathPorts(tc.Config...)
			config := tfsdk.Config{Schema: sch, Raw: newTestPlan(t, sch, map[string]attr.Value{"ports": configPorts}).Raw}
			plan := newTestPlan(t, sch, map[string]attr.Value{"ports": configPorts})
			if tc.DestroyPlan {
				plan = tfsdk.Plan{Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(ctx), nil)}
			}
			stateValue := tfsdk.State{Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(ctx), nil)}
			if !tc.State.IsNull() {
				stateValue = tfsdk.State{Schema: sch, Raw: newTestPlan(t, sch, map[string]attr.Value{"ports": tc.State}).Raw}
			}

			for _, check := range []struct {
				attribute string
				modifier  planmodifier.String
				expect    types.String
			}{
				{"public_path", PortPublicPathFromState(), tc.ExpectPath},
				{"public_path_rewrite", PortPublicPathRewriteFromState(), tc.ExpectRewrite},
			} {
				attributePath := path.Root("ports").AtListIndex(0).AtName(check.attribute)
				var configValue types.String
				require.False(t, config.GetAttribute(ctx, attributePath, &configValue).HasError())
				planValue := configValue
				if configValue.IsNull() {
					planValue = types.StringUnknown()
				}
				if tc.DestroyPlan {
					planValue = types.StringNull()
				}

				resp := &planmodifier.StringResponse{PlanValue: planValue}
				check.modifier.PlanModifyString(ctx, planmodifier.StringRequest{
					Path:        attributePath,
					Config:      config,
					ConfigValue: configValue,
					Plan:        plan,
					PlanValue:   planValue,
					State:       stateValue,
				}, resp)

				require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
				assert.Equal(t, check.expect, resp.PlanValue, check.attribute)
			}
		})
	}
}

func TestConvertResponseToApplicationPortsKeepsClearedRewrite(t *testing.T) {
	t.Parallel()

	prior := publicHTTPApplicationPort(types.StringValue("/api"), types.StringValue(""))
	got := convertResponseToApplicationPorts([]ApplicationPort{prior}, []qovery.ServicePort{{
		Id:                 prior.Id.ValueString(),
		Name:               new("api"),
		InternalPort:       8080,
		Protocol:           qovery.PORTPROTOCOLENUM_HTTP,
		PubliclyAccessible: true,
		PublicPath:         new("/api"),
	}})
	require.Len(t, got, 1)
	assert.Equal(t, types.StringValue(""), got[0].PublicPathRewrite)

	// Without a prior empty rewrite, the API's missing rewrite stays null.
	got = convertResponseToApplicationPorts(nil, []qovery.ServicePort{{Id: "id", Name: new("api"), InternalPort: 8080, Protocol: qovery.PORTPROTOCOLENUM_HTTP, PubliclyAccessible: true}})
	require.Len(t, got, 1)
	assert.True(t, got[0].PublicPathRewrite.IsNull())
}

// The planned ports hold rewrites kept from the state, so the check sees a conflict the
// configuration alone does not show.
func TestValidatePortsPathRewritePlan(t *testing.T) {
	t.Parallel()

	sch := testPublicPathPortsSchema()
	s := types.StringValue
	plan := newTestPlan(t, sch, map[string]attr.Value{"ports": testPublicPathPorts(
		testPublicPathPort{name: s("api"), internalPort: 8080, protocol: s("HTTP"), publicPath: s("/api"), rewrite: s("/")},
		testPublicPathPort{name: s("web"), internalPort: 3000, protocol: s("HTTP"), publicPath: s("/web"), rewrite: s("/v1")},
	)})

	var diags diag.Diagnostics
	validatePortsPathRewritePlan(context.Background(), plan, &diags)
	require.True(t, diags.HasError())

	diags = nil
	validatePortsPathRewritePlan(context.Background(), tfsdk.Plan{Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(context.Background()), nil)}, &diags)
	assert.False(t, diags.HasError())
}
