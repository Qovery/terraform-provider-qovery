package qovery

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/qovery/qovery-client-go"

	domainapierrors "github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/qovery/descriptions"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

const allowedTrafficSourceKindEnvironment = string(qovery.ALLOWEDTRAFFICSOURCEKIND_ENVIRONMENT)

// Ensure provider defined types fully satisfy terraform framework interfaces.
var (
	_ resource.ResourceWithConfigure      = &environmentIsolationAllowedTrafficSourcesResource{}
	_ resource.ResourceWithImportState    = environmentIsolationAllowedTrafficSourcesResource{}
	_ resource.ResourceWithValidateConfig = environmentIsolationAllowedTrafficSourcesResource{}
)

type environmentIsolationAllowedTrafficSourcesResource struct {
	service environment.AllowedTrafficSourcesService
}

func newEnvironmentIsolationAllowedTrafficSourcesResource() resource.Resource {
	return &environmentIsolationAllowedTrafficSourcesResource{}
}

func (r environmentIsolationAllowedTrafficSourcesResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment_isolation_allowed_traffic_sources"
}

func (r *environmentIsolationAllowedTrafficSourcesResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.service = provider.environmentAllowedTrafficSourcesService
}

func (r environmentIsolationAllowedTrafficSourcesResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	kinds := clientEnumToStringArray(qovery.AllowedAllowedTrafficSourceKindEnumValues)
	resp.Schema = schema.Schema{
		MarkdownDescription: environmentIsolationAllowedTrafficSourcesResourceDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: environmentIsolationAllowedTrafficSourcesIDDescription,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"environment_id": schema.StringAttribute{
				MarkdownDescription: environmentIDDescription + recreatesOnChange("list of allowed traffic sources"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					RequiresReplaceIfKnownChange(),
				},
				Validators: []validator.String{validators.NewUUIDValidator()},
			},
			"sources": schema.SetNestedAttribute{
				MarkdownDescription: environmentIsolationAllowedTrafficSourcesDescription,
				Required:            true,
				Validators:          []validator.Set{setvalidator.SizeAtMost(environment.MaxAllowedTrafficSources)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"kind": schema.StringAttribute{
							MarkdownDescription: descriptions.NewStringEnumDescription(environmentIsolationAllowedTrafficSourceKind, kinds, nil),
							Required:            true,
							Validators:          []validator.String{validators.NewStringEnumValidator(kinds)},
						},
						"id": schema.StringAttribute{
							MarkdownDescription: environmentIsolationAllowedTrafficSourceID,
							Required:            true,
							Validators:          []validator.String{validators.NewUUIDValidator()},
						},
					},
				},
			},
		},
	}
}

// ValidateConfig refuses the environment as its own source when both ids are known. Terraform
// validates again at apply, once an id known only then is set, so the entry never reaches Qovery.
func (r environmentIsolationAllowedTrafficSourcesResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config EnvironmentIsolationAllowedTrafficSources
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.EnvironmentId.IsUnknown() || config.EnvironmentId.IsNull() || config.Sources.IsUnknown() || config.Sources.IsNull() {
		return
	}

	for _, element := range config.Sources.Elements() {
		source, ok := element.(types.Object)
		if !ok {
			continue
		}
		kind, kindOK := source.Attributes()["kind"].(types.String)
		id, idOK := source.Attributes()["id"].(types.String)
		if !kindOK || !idOK || kind.ValueString() != allowedTrafficSourceKindEnvironment || id.IsUnknown() || id.ValueString() != config.EnvironmentId.ValueString() {
			continue
		}
		resp.Diagnostics.AddAttributeError(
			path.Root("sources").AtSetValue(element),
			"Invalid allowed traffic source",
			fmt.Sprintf("Environment %s can't be its own allowed traffic source: it already reaches itself. Remove this entry.", id.ValueString()),
		)
	}
}

func (r environmentIsolationAllowedTrafficSourcesResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan EnvironmentIsolationAllowedTrafficSources
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sources, d := toAllowedTrafficSources(ctx, plan.Sources)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	environmentID := ToString(plan.EnvironmentId)
	write, err := r.service.Create(ctx, environmentID, sources)
	r.record(ctx, environmentID, sources, write, err, &resp.State, &resp.Diagnostics, "Error on environment isolation allowed traffic sources create")
}

func (r environmentIsolationAllowedTrafficSourcesResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state EnvironmentIsolationAllowedTrafficSources
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	environmentID := ToString(state.EnvironmentId)
	list, err := r.service.Get(ctx, environmentID)
	if domainapierrors.IsErrHTTPNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error on environment isolation allowed traffic sources read", err.Error())
		return
	}

	tflog.Trace(ctx, "read environment isolation allowed traffic sources", map[string]any{"environment_id": environmentID})
	resp.Diagnostics.Append(resp.State.Set(ctx, convertDomainToEnvironmentIsolationAllowedTrafficSources(environmentID, list))...)
}

func (r environmentIsolationAllowedTrafficSourcesResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state EnvironmentIsolationAllowedTrafficSources
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// environment_id replaces only on a known change, so an unknown one plans an update. Writing the
	// new environment in place would leave the previous one's list in force and untracked.
	if previous, next := ToString(state.EnvironmentId), ToString(plan.EnvironmentId); previous != next {
		resp.Diagnostics.AddError(
			"Error on environment isolation allowed traffic sources update",
			fmt.Sprintf("The allowed traffic sources can't move from environment %s to environment %s in place, and nothing was written. Run terraform apply again: it then replaces the resource, which clears the previous environment's list.", previous, next),
		)
		return
	}

	sources, d := toAllowedTrafficSources(ctx, plan.Sources)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	environmentID := ToString(plan.EnvironmentId)
	write, err := r.service.Set(ctx, environmentID, sources)
	r.record(ctx, environmentID, sources, write, err, &resp.State, &resp.Diagnostics, "Error on environment isolation allowed traffic sources update")
}

func (r environmentIsolationAllowedTrafficSourcesResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state EnvironmentIsolationAllowedTrafficSources
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	environmentID := ToString(state.EnvironmentId)
	write, err := r.service.Clear(ctx, environmentID)
	addAllowedTrafficSourcesWarnings(write, &resp.Diagnostics)
	if err != nil {
		if write.Recorded != nil {
			resp.Diagnostics.Append(resp.State.Set(ctx, convertDomainToEnvironmentIsolationAllowedTrafficSources(environmentID, write.Recorded))...)
		}
		resp.Diagnostics.AddError("Error on environment isolation allowed traffic sources delete", err.Error())
		return
	}

	tflog.Trace(ctx, "deleted environment isolation allowed traffic sources", map[string]any{"environment_id": environmentID})
	resp.State.RemoveResource(ctx)
}

// ImportState imports the allowed traffic sources of an environment using the environment id.
func (r environmentIsolationAllowedTrafficSourcesResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// The configuration holds the canonical form: any other spelling would plan a replacement,
	// whose destroy clears the list.
	parsed, err := uuid.Parse(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error on environment isolation allowed traffic sources import", fmt.Sprintf("%q isn't the id of an environment: %s.", req.ID, err))
		return
	}
	environmentID := parsed.String()
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), environmentID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), environmentID)...)
}

// record sets the state to the list the write left, and adds its warnings and its error. A nil
// list leaves the state as it was: none on Create, the prior one on Update.
func (r environmentIsolationAllowedTrafficSourcesResource) record(ctx context.Context, environmentID string, planned []environment.AllowedTrafficSource, write environment.AllowedTrafficSourcesWrite, err error, state *tfsdk.State, diags *diag.Diagnostics, summary string) {
	if write.Recorded != nil {
		diags.Append(state.Set(ctx, convertDomainToEnvironmentIsolationAllowedTrafficSources(environmentID, write.Recorded))...)
	}
	addAllowedTrafficSourcesWarnings(write, diags)
	if err != nil {
		addAllowedTrafficSourcesError(planned, err, diags, summary)
		return
	}

	tflog.Trace(ctx, "set environment isolation allowed traffic sources", map[string]any{"environment_id": environmentID})
}

func addAllowedTrafficSourcesWarnings(write environment.AllowedTrafficSourcesWrite, diags *diag.Diagnostics) {
	for _, w := range write.Warnings {
		diags.AddWarning("Environment isolation allowed traffic sources", w)
	}
}

// addAllowedTrafficSourcesError writes one diagnostic per refusal of a 400, on the planned entry
// of the same kind and id: a set has no order, so Qovery's index can't point at it.
func addAllowedTrafficSourcesError(planned []environment.AllowedTrafficSource, err error, diags *diag.Diagnostics, summary string) {
	var refused environment.AllowedTrafficSourcesRefusedError
	if !errors.As(err, &refused) || len(refused.Refusals) == 0 {
		diags.AddError(summary, err.Error())
		return
	}

	plannedSet := make(map[environment.AllowedTrafficSource]struct{}, len(planned))
	for _, s := range planned {
		plannedSet[s] = struct{}{}
	}
	for _, refusal := range refused.Refusals {
		source := environment.AllowedTrafficSource{Kind: refusal.Kind, ID: refusal.ID}
		if _, ok := plannedSet[source]; ok && !refusal.WholeRequest() {
			diags.AddAttributeError(path.Root("sources").AtSetValue(allowedTrafficSourceValue(source)), summary, refusal.String())
			continue
		}
		diags.AddError(summary, refusal.String())
	}
}
