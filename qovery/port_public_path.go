package qovery

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/internal/domain/port"
)

// defaultPortPublicPath is the path q-core stores on a public HTTP or GRPC port whose path is
// omitted (PortDomain.DEFAULT_PORT_PATH).
const defaultPortPublicPath = "/"

// portPublicPathModifier plans ports.public_path and ports.public_path_rewrite when the config
// omits them.
//
// Documented exception to the config-is-source-of-truth rule: a path can be set outside
// Terraform (Console, API) to share a custom domain between services, and q-core resets a path
// the update request omits. So an omitted value keeps the one stored on the same port, found by
// name then internal port rather than by list index, so that removing or reordering ports never
// moves a path to another port. A port that is not a public HTTP or GRPC port has no path.
type portPublicPathModifier struct {
	// defaultValue is planned for a port with no stored value: "/" for the path, null for the rewrite.
	defaultValue types.String
}

// PortPublicPathFromState returns the plan modifier for ports.public_path.
func PortPublicPathFromState() planmodifier.String {
	return portPublicPathModifier{defaultValue: types.StringValue(defaultPortPublicPath)}
}

// PortPublicPathRewriteFromState returns the plan modifier for ports.public_path_rewrite.
func PortPublicPathRewriteFromState() planmodifier.String {
	return portPublicPathModifier{defaultValue: types.StringNull()}
}

func (m portPublicPathModifier) Description(_ context.Context) string {
	return "When omitted, keeps the value stored on the port, so a path set outside Terraform survives an apply."
}

func (m portPublicPathModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m portPublicPathModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	portPath := req.Path.ParentPath()
	var publiclyAccessible types.Bool
	var protocol types.String
	var internalPort types.Int64
	var name types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, portPath.AtName("publicly_accessible"), &publiclyAccessible)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, portPath.AtName("protocol"), &protocol)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, portPath.AtName("internal_port"), &internalPort)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, portPath.AtName("name"), &name)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if publiclyAccessible.IsUnknown() || protocol.IsUnknown() || internalPort.IsUnknown() || name.IsUnknown() {
		resp.PlanValue = types.StringUnknown()
		return
	}
	if !publiclyAccessible.ValueBool() || !portProtocolHasPath(protocol) {
		resp.PlanValue = types.StringNull()
		return
	}

	// The port name q-core stores when the name is omitted (see PortNameDefault).
	if name.IsNull() {
		name = types.StringValue(fmt.Sprintf("p%d", internalPort.ValueInt64()))
	}

	var statePorts types.List
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, portPath.ParentPath(), &statePorts)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	stored, found := storedPortValue(statePorts, name.ValueString(), internalPort.ValueInt64(), attributeName(req.Path))
	if found && !stored.IsNull() {
		resp.PlanValue = stored
		return
	}
	resp.PlanValue = m.defaultValue
}

// portProtocolHasPath tells whether q-core keeps a path on a public port of this protocol. A
// null protocol is the schema default, HTTP.
func portProtocolHasPath(protocol types.String) bool {
	if protocol.IsNull() {
		return true
	}
	switch port.Protocol(protocol.ValueString()) {
	case port.ProtocolHTTP, port.ProtocolGRPC:
		return true
	case port.ProtocolTCP, port.ProtocolUDP:
		return false
	}
	return false
}

// storedPortValue returns the attribute of the state port with this name, or failing that with
// this internal port.
func storedPortValue(statePorts types.List, name string, internalPort int64, attribute string) (types.String, bool) {
	if statePorts.IsNull() || statePorts.IsUnknown() {
		return types.StringNull(), false
	}

	var byInternalPort types.String
	foundByInternalPort := false
	for _, element := range statePorts.Elements() {
		object, ok := element.(types.Object)
		if !ok || object.IsNull() || object.IsUnknown() {
			continue
		}
		attributes := object.Attributes()
		value, ok := attributes[attribute].(types.String)
		if !ok || value.IsUnknown() {
			continue
		}
		if stateName, ok := attributes["name"].(types.String); ok && stateName.ValueString() == name {
			return value, true
		}
		if statePort, ok := attributes["internal_port"].(types.Int64); ok && statePort.ValueInt64() == internalPort && !foundByInternalPort {
			byInternalPort, foundByInternalPort = value, true
		}
	}
	return byInternalPort, foundByInternalPort
}

// attributeName returns the last step of p, the name of the attribute it points to.
func attributeName(p path.Path) string {
	steps := p.Steps()
	if len(steps) == 0 {
		return ""
	}
	if name, ok := steps[len(steps)-1].(path.PathStepAttributeName); ok {
		return string(name)
	}
	return ""
}
