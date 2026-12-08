package validators

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PortPublicPathValidator mirrors the q-core checks on public_path and public_path_rewrite
// (PortDomain.createPublicConfig), so an invalid port fails at plan time.
type PortPublicPathValidator struct{}

// Description returns a plain text description of the validator's behavior.
func (v PortPublicPathValidator) Description(_ context.Context) string {
	return "public_path and public_path_rewrite are only valid on a publicly accessible HTTP or GRPC port, start with /, and a rewrite needs a path"
}

// MarkdownDescription returns a markdown formatted description of the validator's behavior.
func (v PortPublicPathValidator) MarkdownDescription(_ context.Context) string {
	return "`public_path` and `public_path_rewrite` are only valid on a publicly accessible `HTTP` or `GRPC` port, start with `/`, and a rewrite needs a path"
}

// ValidateObject checks the public path attributes of one port.
func (v PortPublicPathValidator) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	attrs := req.ConfigValue.Attributes()

	publicPath, _ := attrs["public_path"].(types.String)
	publicPathRewrite, _ := attrs["public_path_rewrite"].(types.String)
	pathSet := !publicPath.IsNull()
	// An empty rewrite clears it: the provider sends no rewrite.
	rewriteSet := !publicPathRewrite.IsNull() && publicPathRewrite.ValueString() != ""
	if !pathSet && !rewriteSet {
		return
	}

	for _, field := range []struct {
		name  string
		value types.String
	}{{"public_path", publicPath}, {"public_path_rewrite", publicPathRewrite}} {
		name, value := field.name, field.value
		if value.IsNull() || value.IsUnknown() || strings.HasPrefix(value.ValueString(), "/") || (name == "public_path_rewrite" && value.ValueString() == "") {
			continue
		}
		resp.Diagnostics.AddAttributeError(
			req.Path.AtName(name),
			"Invalid Port Configuration",
			name+" must start with \"/\".",
		)
	}

	if rewriteSet && !pathSet {
		resp.Diagnostics.AddAttributeError(
			req.Path.AtName("public_path_rewrite"),
			"Invalid Port Configuration",
			"public_path_rewrite requires public_path to be set on the same port.",
		)
	}

	publiclyAccessible, _ := attrs["publicly_accessible"].(types.Bool)
	protocol, _ := attrs["protocol"].(types.String)
	if publiclyAccessible.IsUnknown() || protocol.IsUnknown() {
		return
	}
	// A null protocol is the schema default, HTTP.
	httpOrGRPC := protocol.IsNull() || protocol.ValueString() == "HTTP" || protocol.ValueString() == "GRPC"
	if publiclyAccessible.ValueBool() && httpOrGRPC {
		return
	}
	attribute := "public_path"
	if !pathSet {
		attribute = "public_path_rewrite"
	}
	resp.Diagnostics.AddAttributeError(
		req.Path.AtName(attribute),
		"Invalid Port Configuration",
		"public_path and public_path_rewrite can only be set on a publicly accessible HTTP or GRPC port.",
	)
}

// PortsSamePathRewriteValidator rejects ports of one service with different non-empty
// public_path_rewrite values: q-core allows a single rewrite per service (PortDomain).
type PortsSamePathRewriteValidator struct{}

// Description returns a plain text description of the validator's behavior.
func (v PortsSamePathRewriteValidator) Description(_ context.Context) string {
	return "all ports that set public_path_rewrite must set the same value"
}

// MarkdownDescription returns a markdown formatted description of the validator's behavior.
func (v PortsSamePathRewriteValidator) MarkdownDescription(_ context.Context) string {
	return "all ports that set `public_path_rewrite` must set the same value"
}

// ValidateList checks the configured rewrites of all ports.
func (v PortsSamePathRewriteValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	first := ""
	for i, element := range req.ConfigValue.Elements() {
		object, ok := element.(types.Object)
		if !ok || object.IsNull() || object.IsUnknown() {
			continue
		}
		rewrite, _ := object.Attributes()["public_path_rewrite"].(types.String)
		if rewrite.IsNull() || rewrite.IsUnknown() || rewrite.ValueString() == "" {
			continue
		}
		if first == "" {
			first = rewrite.ValueString()
			continue
		}
		if rewrite.ValueString() != first {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i).AtName("public_path_rewrite"),
				"Invalid Port Configuration",
				"All ports of a service must use the same public_path_rewrite: Qovery supports one rewrite per service. Found \""+first+"\" and \""+rewrite.ValueString()+"\".",
			)
			return
		}
	}
}
