package qovery

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/qovery/descriptions"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

// Ensure provider defined types fully satisfy terraform framework interfaces.
var (
	_ resource.ResourceWithConfigure   = &environmentResource{}
	_ resource.ResourceWithImportState = environmentResource{}
)

type environmentResource struct {
	environmentService environment.Service
}

func newEnvironmentResource() resource.Resource {
	return &environmentResource{}
}

func (r environmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (r *environmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.environmentService = provider.environmentService
}

func (r environmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	envVars := variableListDescriptions("environment_variables", "environment")
	builtInEnvVars := variableListDescriptions("built_in_environment_variables", "environment")
	envVarAliases := variableListDescriptions("environment_variable_aliases", "environment")
	envVarOverrides := variableListDescriptions("environment_variable_overrides", "environment")
	secrets := variableListDescriptions("secrets", "environment")
	secretAliases := variableListDescriptions("secret_aliases", "environment")
	secretOverrides := variableListDescriptions("secret_overrides", "environment")

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Qovery environment: a group of services of a project, deployed together to one cluster.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: idDescription("environment"),
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: environmentProjectIDDescription + recreatesOnChange("environment"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					RequiresReplaceIfKnownChange(),
				},
				Validators: []validator.String{validators.NewUUIDValidator()},
			},
			"cluster_id": schema.StringAttribute{
				MarkdownDescription: environmentClusterIDDescription + recreatesOnChange("environment"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					RequiresReplaceIfKnownChange(),
				},
				Validators: []validator.String{validators.NewUUIDValidator()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: nameDescription("environment"),
				Required:            true,
			},
			"mode": schema.StringAttribute{
				MarkdownDescription: descriptions.NewStringEnumDescription(
					environmentModeDescription,
					clientEnumToStringArray(environment.AllowedModeValues),
					new(environment.DefaultMode.String()),
				),
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(environment.DefaultMode.String()),
				Validators: []validator.String{
					validators.NewStringEnumValidator(clientEnumToStringArray(environment.AllowedModeValues)),
				},
			},
			"on_demand_preview": schema.BoolAttribute{
				MarkdownDescription: environmentOnDemandPreviewDescription + environmentOnDemandPreviewRemovalNote,
				Optional:            true,
				Computed:            true,
				// Documented exception to the config-is-source-of-truth rule: removal keeps the value,
				// so an undeclared value set in the Console is never reset. Not UseStateForUnknown: it
				// plans the null prior of a state written before the attribute existed.
				PlanModifiers: []planmodifier.Bool{
					FalseOnCreateBool(),
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"isolated": schema.BoolAttribute{
				MarkdownDescription: environmentIsolatedDescription + environmentIsolatedRemovalNote,
				Optional:            true,
				Computed:            true,
				// Documented exception to the config-is-source-of-truth rule: removal keeps the value.
				// No default: an unset value is unknown on create, and Qovery takes the cluster's.
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"built_in_environment_variables": schema.ListNestedAttribute{
				MarkdownDescription: builtInEnvVars.List,
				Computed:            true,
				PlanModifiers: []planmodifier.List{
					UseStateUnlessNameChanges(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: builtInEnvVars.ID,
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: builtInEnvVars.Key,
							Computed:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: builtInEnvVars.Value,
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: builtInEnvVars.Description,
							Computed:            true,
						},
					},
				},
			},
			"environment_variables": schema.SetNestedAttribute{
				MarkdownDescription: envVars.List,
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: envVars.ID,
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: envVars.Key,
							Required:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: envVars.Value,
							Required:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: envVars.Description,
							Optional:            true,
						},
					},
				},
			},
			"environment_variable_aliases": schema.SetNestedAttribute{
				MarkdownDescription: envVarAliases.List + qoveryOutputAliasesNote,
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: envVarAliases.ID,
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: envVarAliases.Key,
							Required:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: envVarAliases.Value,
							Required:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: envVarAliases.Description,
							Optional:            true,
						},
					},
				},
			},
			"environment_variable_overrides": schema.SetNestedAttribute{
				MarkdownDescription: envVarOverrides.List,
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: envVarOverrides.ID,
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: envVarOverrides.Key,
							Required:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: envVarOverrides.Value,
							Required:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: envVarOverrides.Description,
							Optional:            true,
						},
					},
				},
			},
			"secrets": secretsResourceAttribute(secrets),
			"secret_aliases": schema.SetNestedAttribute{
				MarkdownDescription: secretAliases.List + qoveryOutputAliasesNote,
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: secretAliases.ID,
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: secretAliases.Key,
							Required:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: secretAliases.Value,
							Required:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: secretAliases.Description,
							Optional:            true,
						},
					},
				},
			},
			"secret_overrides": schema.SetNestedAttribute{
				MarkdownDescription: secretOverrides.List,
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: secretOverrides.ID,
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: secretOverrides.Key,
							Required:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: secretOverrides.Value,
							Required:            true,
							Sensitive:           true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: secretOverrides.Description,
							Optional:            true,
						},
					},
				},
			},
			"environment_variable_files": environmentVariableFilesSchemaAttribute("environment"),
			"secret_files":               secretFilesSchemaAttribute("environment"),
			"external_secrets":           externalSecretsSchemaAttribute("environment"),
			"external_secret_files":      externalSecretFilesSchemaAttribute("environment"),
		},
	}
}

// Create qovery environment resource
func (r environmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan Environment
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create new environment
	secretValuesWo := secretValuesWoFromConfig(ctx, req.Config, plan.SecretList(), nil, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	request, err := plan.toCreateEnvironmentRequest(secretValuesWo)
	if err != nil {
		resp.Diagnostics.AddError(err.Error(), err.Error())
		return
	}

	env, err := r.environmentService.Create(ctx, plan.ProjectId.ValueString(), *request)
	if err != nil {
		resp.Diagnostics.AddError("Error on environment create", err.Error())
		if env == nil {
			return
		}
		// The environment exists in Qovery: save it so Terraform taints it instead of orphaning it.
		resp.Diagnostics.Append(resp.State.Set(ctx, convertDomainEnvironmentToEnvironment(ctx, plan, withoutUndeclaredQoveryAliases(plan, env)))...)
		return
	}

	// Initialize state values
	state := convertDomainEnvironmentToEnvironment(ctx, plan, withoutUndeclaredQoveryAliases(plan, env))
	tflog.Trace(ctx, "created environment", map[string]any{"environment_id": state.Id.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Read qovery environment resource
func (r environmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state Environment
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get environment from the API
	env, err := r.environmentService.Get(ctx, state.Id.ValueString())
	if handleDomainReadNotFound(ctx, resp, err, "Error on environment read") {
		return
	}

	// Refresh state values
	state = convertDomainEnvironmentToEnvironment(ctx, state, withoutUndeclaredQoveryAliases(state, env))
	tflog.Trace(ctx, "read environment", map[string]any{"environment_id": state.Id.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update qovery environment resource
func (r environmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Get plan and current state
	var plan, state Environment
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	secretValuesWo := secretValuesWoFromConfig(ctx, req.Config, plan.SecretList(), state.SecretList(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	var configOnDemandPreview types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("on_demand_preview"), &configOnDemandPreview)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var configIsolated types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("isolated"), &configIsolated)...)
	if resp.Diagnostics.HasError() {
		return
	}
	request, err := plan.toUpdateEnvironmentRequest(state, secretValuesWo, configOnDemandPreview, configIsolated)
	if err != nil {
		resp.Diagnostics.AddError(err.Error(), err.Error())
		return
	}

	// Update environment in the backend
	env, err := r.environmentService.Update(ctx, state.Id.ValueString(), *request)
	if err != nil {
		resp.Diagnostics.AddError("Error on environment update", err.Error())
		return
	}

	// Update state values
	state = convertDomainEnvironmentToEnvironment(ctx, plan, withoutUndeclaredQoveryAliases(plan, env))
	tflog.Trace(ctx, "updated environment", map[string]any{"environment_id": state.Id.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete qovery environment resource
func (r environmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Get current state
	var state Environment
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Delete environment
	err := r.environmentService.Delete(ctx, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error on environment delete", err.Error())
		return
	}

	tflog.Trace(ctx, "deleted environment", map[string]any{"environment_id": state.Id.ValueString()})

	// Remove environment from state
	resp.State.RemoveResource(ctx)
}

// ImportState imports a qovery environment resource using its id
func (r environmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
