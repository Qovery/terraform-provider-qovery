//go:build unit || !integration

package validators

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

var publicPathPortAttrTypes = map[string]attr.Type{
	"publicly_accessible": types.BoolType,
	"protocol":            types.StringType,
	"public_path":         types.StringType,
	"public_path_rewrite": types.StringType,
}

func publicPathPort(publiclyAccessible attr.Value, protocol, publicPath, rewrite types.String) types.Object {
	return types.ObjectValueMust(publicPathPortAttrTypes, map[string]attr.Value{
		"publicly_accessible": publiclyAccessible,
		"protocol":            protocol,
		"public_path":         publicPath,
		"public_path_rewrite": rewrite,
	})
}

func TestPortPublicPathValidator(t *testing.T) {
	t.Parallel()

	public, private := types.BoolValue(true), types.BoolValue(false)
	null := types.StringNull()
	s := types.StringValue

	testCases := []struct {
		TestName    string
		ConfigValue types.Object
		ErrorPaths  []string
	}{
		{TestName: "no_path_is_valid_on_any_port", ConfigValue: publicPathPort(private, s("TCP"), null, null)},
		{TestName: "path_and_rewrite_on_public_http", ConfigValue: publicPathPort(public, s("HTTP"), s("/api"), s("/"))},
		{TestName: "path_on_public_grpc", ConfigValue: publicPathPort(public, s("GRPC"), s("/grpc"), null)},
		{TestName: "null_protocol_is_the_http_default", ConfigValue: publicPathPort(public, null, s("/api"), null)},
		{TestName: "path_on_public_tcp", ConfigValue: publicPathPort(public, s("TCP"), s("/api"), null), ErrorPaths: []string{"ports[0].public_path"}},
		{TestName: "path_on_public_udp", ConfigValue: publicPathPort(public, s("UDP"), s("/api"), null), ErrorPaths: []string{"ports[0].public_path"}},
		{TestName: "path_on_private_http", ConfigValue: publicPathPort(private, s("HTTP"), s("/api"), null), ErrorPaths: []string{"ports[0].public_path"}},
		{TestName: "path_without_leading_slash", ConfigValue: publicPathPort(public, s("HTTP"), s("api"), null), ErrorPaths: []string{"ports[0].public_path"}},
		{TestName: "rewrite_without_leading_slash", ConfigValue: publicPathPort(public, s("HTTP"), s("/api"), s("v1")), ErrorPaths: []string{"ports[0].public_path_rewrite"}},
		{TestName: "empty_rewrite_removes_it", ConfigValue: publicPathPort(public, s("HTTP"), s("/api"), s(""))},
		{TestName: "empty_rewrite_alone", ConfigValue: publicPathPort(public, s("HTTP"), null, s(""))},
		{TestName: "rewrite_without_path", ConfigValue: publicPathPort(public, s("HTTP"), null, s("/")), ErrorPaths: []string{"ports[0].public_path_rewrite"}},
		{TestName: "rewrite_alone_on_tcp", ConfigValue: publicPathPort(public, s("TCP"), null, s("/")), ErrorPaths: []string{"ports[0].public_path_rewrite", "ports[0].public_path_rewrite"}},
		{TestName: "unknown_values_are_skipped", ConfigValue: publicPathPort(types.BoolUnknown(), types.StringUnknown(), types.StringUnknown(), null)},
		{TestName: "null_object", ConfigValue: types.ObjectNull(publicPathPortAttrTypes)},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			resp := &validator.ObjectResponse{}
			PortPublicPathValidator{}.ValidateObject(context.Background(), validator.ObjectRequest{
				Path:        path.Root("ports").AtListIndex(0),
				ConfigValue: tc.ConfigValue,
			}, resp)

			assert.Len(t, resp.Diagnostics.Errors(), len(tc.ErrorPaths))
			errorPaths := make([]string, 0, resp.Diagnostics.ErrorsCount())
			for _, d := range resp.Diagnostics.Errors() {
				if withPath, ok := d.(interface{ Path() path.Path }); ok {
					errorPaths = append(errorPaths, withPath.Path().String())
				}
			}
			if len(tc.ErrorPaths) == 0 {
				assert.Empty(t, errorPaths)
				return
			}
			assert.Equal(t, tc.ErrorPaths, errorPaths)
		})
	}
}

func TestCheckSamePathRewrite(t *testing.T) {
	t.Parallel()

	s := types.StringValue
	null := types.StringNull()
	public := types.BoolValue(true)
	list := func(rewrites ...types.String) types.List {
		elements := make([]attr.Value, 0, len(rewrites))
		for _, r := range rewrites {
			elements = append(elements, publicPathPort(public, s("HTTP"), s("/x"), r))
		}
		return types.ListValueMust(types.ObjectType{AttrTypes: publicPathPortAttrTypes}, elements)
	}

	testCases := []struct {
		TestName   string
		Ports      types.List
		ErrorPaths []string
	}{
		{TestName: "same_rewrite", Ports: list(s("/"), s("/"))},
		{TestName: "one_rewrite", Ports: list(s("/"), null, s(""))},
		{TestName: "different_rewrites", Ports: list(s("/"), null, s("/v1")), ErrorPaths: []string{"ports[2].public_path_rewrite"}},
		{TestName: "unknown_rewrite_is_skipped", Ports: list(s("/"), types.StringUnknown())},
		{TestName: "null_list", Ports: types.ListNull(types.ObjectType{AttrTypes: publicPathPortAttrTypes})},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			var diags diag.Diagnostics
			CheckSamePathRewrite(tc.Ports, path.Root("ports"), &diags)

			assert.Len(t, diags.Errors(), len(tc.ErrorPaths))
			errorPaths := make([]string, 0, diags.ErrorsCount())
			for _, d := range diags.Errors() {
				if withPath, ok := d.(interface{ Path() path.Path }); ok {
					errorPaths = append(errorPaths, withPath.Path().String())
				}
			}
			if len(tc.ErrorPaths) == 0 {
				assert.Empty(t, errorPaths)
				return
			}
			assert.Equal(t, tc.ErrorPaths, errorPaths)
		})
	}
}
