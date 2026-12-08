package qovery

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/internal/domain/port"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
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

	var configPorts, statePorts types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, portPath.ParentPath(), &configPorts)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, portPath.ParentPath(), &statePorts)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	planned := portIdentityKey{
		name:         effectivePortName(name, internalPort),
		internalPort: internalPort.ValueInt64(),
		protocol:     protocolOrDefault(protocol),
	}
	configuredNames, namesKnown := configuredPortNames(configPorts)
	stored, found, fellBack := storedPortValue(statePorts, configuredNames, planned, attributeName(req.Path))
	if fellBack && !namesKnown {
		// A configured name known only at apply could claim the prior port: decide then.
		resp.PlanValue = types.StringUnknown()
		return
	}
	if found && !stored.IsNull() {
		resp.PlanValue = stored
		return
	}
	resp.PlanValue = m.defaultValue
}

// publicPathRewriteRequest returns the rewrite to send: none for null, unknown or an empty
// rewrite, which clears it.
func publicPathRewriteRequest(rewrite types.String) *string {
	if rewrite.IsNull() || rewrite.IsUnknown() || rewrite.ValueString() == "" {
		return nil
	}
	return rewrite.ValueStringPointer()
}

// publicPathRewriteFromAPI returns the rewrite the API holds, or the empty rewrite of the prior
// value when the API holds none: an empty rewrite clears it, and the API stores no rewrite then.
func publicPathRewriteFromAPI(api types.String, prior types.String) types.String {
	if api.IsNull() && !prior.IsNull() && !prior.IsUnknown() && prior.ValueString() == "" {
		return prior
	}
	return api
}

// validatePortsPathRewritePlan checks the planned ports, which hold the rewrites kept from the
// state, against the single rewrite q-core allows per service.
func validatePortsPathRewritePlan(ctx context.Context, plan tfsdk.Plan, diags *diag.Diagnostics) {
	if plan.Raw.IsNull() {
		return
	}
	var ports types.List
	diags.Append(plan.GetAttribute(ctx, path.Root("ports"), &ports)...)
	if diags.HasError() {
		return
	}
	validators.CheckSamePathRewrite(ports, path.Root("ports"), diags)
}

// priorPortRewrite is the rewrite a port held before a refresh, with the identity used to find it.
type priorPortRewrite struct {
	id, name string
	rewrite  types.String
}

// priorRewriteOf returns the prior rewrite of the port with this ID, or failing that, of the one
// with this name, the order reorderPortsPreservingState matches ports in.
func priorRewriteOf(prior []priorPortRewrite, id, name string) types.String {
	for _, p := range prior {
		if id != "" && p.id == id {
			return p.rewrite
		}
	}
	for _, p := range prior {
		if name != "" && p.name == name {
			return p.rewrite
		}
	}
	return types.StringNull()
}

// portIdentityKey identifies a port across the configuration and the state.
type portIdentityKey struct {
	name         string
	internalPort int64
	protocol     string
}

// effectivePortName returns the configured name, or the one q-core stores when it is omitted
// (see PortNameDefault).
func effectivePortName(name types.String, internalPort types.Int64) string {
	if name.IsNull() || name.IsUnknown() {
		return fmt.Sprintf("p%d", internalPort.ValueInt64())
	}
	return name.ValueString()
}

// protocolOrDefault returns the protocol, or the schema default, HTTP, when it is null.
func protocolOrDefault(protocol types.String) string {
	if protocol.IsNull() || protocol.IsUnknown() {
		return port.DefaultProtocol.String()
	}
	return protocol.ValueString()
}

// portProtocolHasPath tells whether q-core keeps a path on a public port of this protocol. A
// null protocol is the schema default, HTTP.
func portProtocolHasPath(protocol types.String) bool {
	switch port.Protocol(protocolOrDefault(protocol)) {
	case port.ProtocolHTTP, port.ProtocolGRPC:
		return true
	case port.ProtocolTCP, port.ProtocolUDP:
		return false
	}
	return false
}

// configuredPortNames returns the names, explicit or default, of the configured ports, and
// whether all of them are known.
func configuredPortNames(configPorts types.List) (map[string]bool, bool) {
	names := map[string]bool{}
	if configPorts.IsNull() {
		return names, true
	}
	if configPorts.IsUnknown() {
		return names, false
	}
	known := true
	for _, element := range configPorts.Elements() {
		object, ok := element.(types.Object)
		if !ok || object.IsNull() || object.IsUnknown() {
			continue
		}
		name, _ := object.Attributes()["name"].(types.String)
		internalPort, _ := object.Attributes()["internal_port"].(types.Int64)
		if name.IsUnknown() || (name.IsNull() && internalPort.IsUnknown()) {
			known = false
			continue
		}
		names[effectivePortName(name, internalPort)] = true
	}
	return names, known
}

// storedPortValue returns the attribute of the state port with the planned port's name. Failing
// that, for a renamed port, it falls back to the one state port with the same internal port and
// protocol whose name no configured port claims, so a path never moves to a port that sits
// beside the one that holds it. fellBack tells whether a fallback candidate was considered.
func storedPortValue(statePorts types.List, configuredNames map[string]bool, planned portIdentityKey, attribute string) (value types.String, found bool, fellBack bool) {
	if statePorts.IsNull() || statePorts.IsUnknown() {
		return types.StringNull(), false, false
	}

	var fallback types.String
	fallbacks := 0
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
		stateName, _ := attributes["name"].(types.String)
		if stateName.ValueString() == planned.name {
			return value, true, false
		}
		statePort, _ := attributes["internal_port"].(types.Int64)
		stateProtocol, _ := attributes["protocol"].(types.String)
		if statePort.ValueInt64() == planned.internalPort && protocolOrDefault(stateProtocol) == planned.protocol && !configuredNames[stateName.ValueString()] {
			fallback = value
			fallbacks++
		}
	}
	if fallbacks == 1 {
		return fallback, true, true
	}
	return types.StringNull(), false, fallbacks > 0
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
