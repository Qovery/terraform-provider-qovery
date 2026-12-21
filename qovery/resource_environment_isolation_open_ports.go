package qovery

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/qovery/qovery-client-go"

	domainapierrors "github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/qovery/descriptions"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

const (
	minIsolationOpenPort = 1
	maxIsolationOpenPort = 65535
)

// Ensure provider defined types fully satisfy terraform framework interfaces.
var (
	_ resource.ResourceWithConfigure   = &environmentIsolationOpenPortsResource{}
	_ resource.ResourceWithImportState = environmentIsolationOpenPortsResource{}
)

type environmentIsolationOpenPortsResource struct {
	service environment.IsolationOpenPortsService
}

func newEnvironmentIsolationOpenPortsResource() resource.Resource {
	return &environmentIsolationOpenPortsResource{}
}

func (r environmentIsolationOpenPortsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment_isolation_open_ports"
}

func (r *environmentIsolationOpenPortsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	provider, ok := req.ProviderData.(*qProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *qProvider, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.service = provider.environmentIsolationOpenPortsService
}

func (r environmentIsolationOpenPortsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: environmentIsolationOpenPortsResourceDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: environmentIsolationOpenPortsIDDescription,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"environment_id": schema.StringAttribute{
				MarkdownDescription: environmentIDDescription + recreatesOnChange("list of open ports"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					RequiresReplaceIfKnownChange(),
				},
				Validators: []validator.String{validators.NewUUIDValidator()},
			},
			"ports": schema.SetNestedAttribute{
				MarkdownDescription: environmentIsolationOpenPortsDescription,
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"service_id": schema.StringAttribute{
							MarkdownDescription: environmentIsolationOpenPortServiceID,
							Required:            true,
							Validators:          []validator.String{validators.NewUUIDValidator()},
						},
						"port": schema.Int64Attribute{
							MarkdownDescription: descriptions.NewInt64MinMaxDescription(environmentIsolationOpenPortPort, minIsolationOpenPort, maxIsolationOpenPort, nil),
							Required:            true,
							Validators:          []validator.Int64{int64validator.Between(minIsolationOpenPort, maxIsolationOpenPort)},
						},
						"protocol": schema.StringAttribute{
							MarkdownDescription: descriptions.NewStringEnumDescription(environmentIsolationOpenPortProtocol, clientEnumToStringArray(qovery.AllowedEnvironmentNetworkIsolationPortProtocolEnumEnumValues), nil),
							Required:            true,
							Validators: []validator.String{
								validators.NewStringEnumValidator(clientEnumToStringArray(qovery.AllowedEnvironmentNetworkIsolationPortProtocolEnumEnumValues)),
							},
						},
					},
				},
			},
		},
	}
}

// Create qovery environment isolation open ports resource
func (r environmentIsolationOpenPortsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan EnvironmentIsolationOpenPorts
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.set(ctx, plan, &resp.State, &resp.Diagnostics, "Error on environment isolation open ports create")
}

// Read qovery environment isolation open ports resource
func (r environmentIsolationOpenPortsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state EnvironmentIsolationOpenPorts
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only a real 404 removes the resource: a 403 can be a token that lost access, and a later
	// destroy must still clear the ports.
	env, err := r.service.Get(ctx, ToString(state.EnvironmentId))
	if domainapierrors.IsErrHTTPNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error on environment isolation open ports read", err.Error())
		return
	}

	state = convertDomainEnvironmentToEnvironmentIsolationOpenPorts(env)
	tflog.Trace(ctx, "read environment isolation open ports", map[string]any{"environment_id": state.EnvironmentId.ValueString()})

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update qovery environment isolation open ports resource
func (r environmentIsolationOpenPortsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state EnvironmentIsolationOpenPorts
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// environment_id replaces only on a known change, so an unknown one plans an update. Writing the
	// new environment in place would leave the previous one's ports open and untracked.
	if previous, next := ToString(state.EnvironmentId), ToString(plan.EnvironmentId); previous != next {
		resp.Diagnostics.AddError(
			"Error on environment isolation open ports update",
			fmt.Sprintf("The open ports can't move from environment %s to environment %s in place, and nothing was written. Run terraform apply again: it then replaces the resource, which clears the previous environment's list.", previous, next),
		)
		return
	}

	r.set(ctx, plan, &resp.State, &resp.Diagnostics, "Error on environment isolation open ports update")
}

// Delete qovery environment isolation open ports resource
func (r environmentIsolationOpenPortsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state EnvironmentIsolationOpenPorts
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.service.Clear(ctx, ToString(state.EnvironmentId)); err != nil {
		resp.Diagnostics.AddError("Error on environment isolation open ports delete", err.Error())
		return
	}

	tflog.Trace(ctx, "deleted environment isolation open ports", map[string]any{"environment_id": state.EnvironmentId.ValueString()})

	resp.State.RemoveResource(ctx)
}

// ImportState imports the open ports of an environment using the environment id.
func (r environmentIsolationOpenPortsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	env, err := r.service.Get(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error on environment isolation open ports import", err.Error())
		return
	}
	if env.Mode == environment.ModePreview {
		resp.Diagnostics.AddError("Error on environment isolation open ports import", environment.ErrPreviewEnvironmentOpenPortsImport.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), req.ID)...)
}

// set writes the planned ports. The state takes the list Qovery answers with, even when it lacks
// a planned port, so it never claims a port Qovery didn't keep.
func (r environmentIsolationOpenPortsResource) set(ctx context.Context, plan EnvironmentIsolationOpenPorts, state *tfsdk.State, diags *diag.Diagnostics, summary string) {
	ports, d := toIsolationOpenPorts(ctx, plan.Ports)
	diags.Append(d...)
	if diags.HasError() {
		return
	}

	env, err := r.service.Set(ctx, ToString(plan.EnvironmentId), ports)
	if env != nil {
		diags.Append(state.Set(ctx, convertDomainEnvironmentToEnvironmentIsolationOpenPorts(env))...)
	}
	if err != nil {
		diags.AddError(summary, err.Error())
		return
	}

	tflog.Trace(ctx, "set environment isolation open ports", map[string]any{"environment_id": ToString(plan.EnvironmentId)})
}
