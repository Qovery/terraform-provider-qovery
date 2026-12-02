package qovery

import (
	"context"
	"fmt"

	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

var _ resource.ConfigValidator = applicationSourceValidator{}

var errApplicationSourceMissing = errors.New("set git_repository or source.image on the application")

type ApplicationSource struct {
	Image *ApplicationSourceImage `tfsdk:"image"`
}

type ApplicationSourceImage struct {
	RegistryID types.String `tfsdk:"registry_id"`
	ImageName  types.String `tfsdk:"image_name"`
	Tag        types.String `tfsdk:"tag"`
}

func applicationSourceResourceSchemaAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: applicationSourceDescription + applicationSourceWriteNote,
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"image": schema.SingleNestedAttribute{
				MarkdownDescription: jobSourceImageDescription,
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"registry_id": schema.StringAttribute{
						MarkdownDescription: containerImageRegistryIDDescription,
						Required:            true,
						Validators:          []validator.String{validators.NewUUIDValidator()},
					},
					"image_name": schema.StringAttribute{
						MarkdownDescription: containerImageNameDescription,
						Required:            true,
					},
					"tag": schema.StringAttribute{
						MarkdownDescription: containerImageTagDescription,
						Required:            true,
					},
				},
			},
		},
	}
}

func applicationSourceDataSourceSchemaAttribute() datasourceschema.SingleNestedAttribute {
	return datasourceschema.SingleNestedAttribute{
		MarkdownDescription: applicationSourceDescription,
		Computed:            true,
		Attributes: map[string]datasourceschema.Attribute{
			"image": datasourceschema.SingleNestedAttribute{
				MarkdownDescription: jobSourceImageDescription,
				Computed:            true,
				Attributes: map[string]datasourceschema.Attribute{
					"registry_id": datasourceschema.StringAttribute{MarkdownDescription: containerImageRegistryIDDescription, Computed: true},
					"image_name":  datasourceschema.StringAttribute{MarkdownDescription: containerImageNameDescription, Computed: true},
					"tag":         datasourceschema.StringAttribute{MarkdownDescription: containerImageTagDescription, Computed: true},
				},
			},
		},
	}
}

func (s *ApplicationSource) image() *ApplicationSourceImage {
	if s == nil {
		return nil
	}
	return s.Image
}

func (i ApplicationSourceImage) toSourceRequest() *qovery.ContainerSourceRequest {
	image := qovery.NewContainerSourceRequestOneOfImage(ToString(i.RegistryID), ToString(i.ImageName), ToString(i.Tag))
	source := qovery.ContainerSourceRequestOneOfAsContainerSourceRequest(qovery.NewContainerSourceRequestOneOf(*image))
	return &source
}

// applicationSourceFromAPI returns the source to store, nil for an application built from Git.
func applicationSourceFromAPI(source *qovery.ContainerSourceResponse) *ApplicationSource {
	if source == nil || source.ContainerSourceResponseOneOf == nil {
		return nil
	}

	image := source.ContainerSourceResponseOneOf.Image
	return &ApplicationSource{
		Image: &ApplicationSourceImage{
			RegistryID: FromString(image.Registry.Id),
			ImageName:  FromString(image.ImageName),
			Tag:        FromString(image.Tag),
		},
	}
}

// applicationRequestSource holds the fields that tell the API what an application runs.
type applicationRequestSource struct {
	GitRepository *qovery.ApplicationGitRepositoryRequest
	Source        *qovery.ContainerSourceRequest
}

// sourceOnCreate sends source.image for an image application, and the flat git_repository for a Git
// one, as before source existed.
func (app Application) sourceOnCreate() (applicationRequestSource, error) {
	if image := app.Source.image(); image != nil {
		return applicationRequestSource{Source: image.toSourceRequest()}, nil
	}
	if app.GitRepository == nil {
		return applicationRequestSource{}, errApplicationSourceMissing
	}

	gitRepository, err := app.GitRepository.toCreateRequest()
	if err != nil {
		return applicationRequestSource{}, err
	}
	return applicationRequestSource{GitRepository: &gitRepository}, nil
}

// sourceOnUpdate is sourceOnCreate, except for a switch from an image back to Git: the API never
// switches the source on the flat git_repository, so it gets source.git_repository.
func (app Application) sourceOnUpdate(state Application) (applicationRequestSource, error) {
	if app.GitRepository == nil || state.Source.image() == nil {
		return app.sourceOnCreate()
	}

	repository, err := app.GitRepository.toCreateRequest()
	if err != nil {
		return applicationRequestSource{}, err
	}
	gitRepository := qovery.ContainerGitRepositorySourceRequest{
		Url:                    repository.Url,
		Branch:                 repository.Branch,
		RootPath:               repository.RootPath,
		GitTokenId:             repository.GitTokenId,
		Provider:               repository.Provider,
		DockerfilePath:         ToString(app.DockerfilePath),
		DockerTargetBuildStage: ToNullableString(app.DockerTargetBuildStage),
	}
	source := qovery.ContainerSourceRequestOneOf1AsContainerSourceRequest(qovery.NewContainerSourceRequestOneOf1(gitRepository))
	return applicationRequestSource{Source: &source}, nil
}

// applicationRunsImageAt reads source of an application configuration, plan or state. known is
// false while source is unknown.
func applicationRunsImageAt(ctx context.Context, data attributeGetter) (runsImage bool, known bool, diags diag.Diagnostics) {
	var source types.Object
	diags = data.GetAttribute(ctx, path.Root("source"), &source)
	return !source.IsNull() && !source.IsUnknown(), !source.IsUnknown(), diags
}

// applicationAutoDeployDefaultModifier plans the default of an omitted auto_deploy: true for an
// application built from Git, false for one that runs source.image, the only value the API accepts.
type applicationAutoDeployDefaultModifier struct{}

func (m applicationAutoDeployDefaultModifier) Description(_ context.Context) string {
	return fmt.Sprintf("Defaults to %t, or to false on an application with source.image.", serviceAutoDeployDefault)
}

func (m applicationAutoDeployDefaultModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m applicationAutoDeployDefaultModifier) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if !req.ConfigValue.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	runsImage, known, diags := applicationRunsImageAt(ctx, req.Plan)
	resp.Diagnostics.Append(diags...)
	switch {
	case diags.HasError():
		return
	case !known:
		resp.PlanValue = types.BoolUnknown()
	case runsImage:
		resp.PlanValue = types.BoolValue(false)
	default:
		resp.PlanValue = types.BoolValue(serviceAutoDeployDefault)
	}
}

// ApplicationAutoDeployDefault returns the plan modifier for auto_deploy on qovery_application.
func ApplicationAutoDeployDefault() planmodifier.Bool {
	return applicationAutoDeployDefaultModifier{}
}

// applicationBuildModeDefaultModifier plans the default of an omitted build_mode: DOCKER for an
// application built from Git, none for one that runs source.image, which the API reads as null.
type applicationBuildModeDefaultModifier struct{}

func (m applicationBuildModeDefaultModifier) Description(_ context.Context) string {
	return fmt.Sprintf("Defaults to %s, or to none on an application with source.image.", applicationBuildModeDefault)
}

func (m applicationBuildModeDefaultModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m applicationBuildModeDefaultModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	runsImage, known, diags := applicationRunsImageAt(ctx, req.Plan)
	resp.Diagnostics.Append(diags...)
	switch {
	case diags.HasError():
		return
	case !known:
		resp.PlanValue = types.StringUnknown()
	case runsImage:
		resp.PlanValue = types.StringNull()
	default:
		resp.PlanValue = types.StringValue(applicationBuildModeDefault)
	}
}

// ApplicationBuildModeDefault returns the plan modifier for build_mode on qovery_application.
func ApplicationBuildModeDefault() planmodifier.String {
	return applicationBuildModeDefaultModifier{}
}

// applicationSourceConfig holds the configuration values that decide what an application runs.
type applicationSourceConfig struct {
	Source                 types.Object
	GitRepository          types.Object
	BuildMode              types.String
	DockerfilePath         types.String
	DockerTargetBuildStage types.String
	BuildSettings          types.Object
	DeploymentRestrictions types.Set
	AutoDeploy             types.Bool
}

// validate checks that the application is built from Git or runs a registry image, and refuses
// with an image the attributes the API refuses. An unknown source skips the checks; an unknown
// git_repository, build_mode, dockerfile_path, docker_target_build_stage or build_settings counts
// as set, an unknown deployment_restrictions or auto_deploy as unset.
func (c applicationSourceConfig) validate() diag.Diagnostics {
	var diags diag.Diagnostics
	if c.Source.IsUnknown() {
		return diags
	}

	switch {
	case c.Source.IsNull() && c.GitRepository.IsNull():
		diags.AddError("Missing application source",
			"Set git_repository to build the application from Git, or source.image to run an image from a container registry.")
		return diags
	case c.Source.IsNull():
		return diags
	case !c.GitRepository.IsNull():
		diags.AddAttributeError(path.Root("source"), "Conflicting application source",
			"Set either git_repository or source.image, not both: remove git_repository to run the image, or source to build the application from Git.")
		return diags
	}

	gitOnly := []struct {
		name string
		set  bool
	}{
		{"build_mode", !c.BuildMode.IsNull()},
		{"dockerfile_path", !c.DockerfilePath.IsNull()},
		{"docker_target_build_stage", !c.DockerTargetBuildStage.IsNull()},
		{"build_settings", !c.BuildSettings.IsNull()},
		{"deployment_restrictions", !c.DeploymentRestrictions.IsUnknown() && len(c.DeploymentRestrictions.Elements()) > 0},
	}
	for _, attribute := range gitOnly {
		if attribute.set {
			diags.AddAttributeError(path.Root(attribute.name), attribute.name+" needs git_repository",
				fmt.Sprintf("Qovery builds nothing for an application that runs source.image. Remove %s, or set git_repository instead of source.", attribute.name))
		}
	}

	if !c.AutoDeploy.IsUnknown() && c.AutoDeploy.ValueBool() {
		diags.AddAttributeError(path.Root("auto_deploy"), "auto_deploy needs git_repository",
			"Nothing redeploys an application that runs source.image on a new tag. Remove auto_deploy, or set it to false.")
	}

	return diags
}

// applicationSourceValidator rejects an application configuration with both git_repository and
// source.image, or neither, and the Git build attributes next to source.image.
type applicationSourceValidator struct{}

func (v applicationSourceValidator) Description(_ context.Context) string {
	return "Checks that the application is built from git_repository or runs source.image."
}

func (v applicationSourceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v applicationSourceValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg applicationSourceConfig
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("source"), &cfg.Source)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("git_repository"), &cfg.GitRepository)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("build_mode"), &cfg.BuildMode)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("dockerfile_path"), &cfg.DockerfilePath)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("docker_target_build_stage"), &cfg.DockerTargetBuildStage)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("build_settings"), &cfg.BuildSettings)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("deployment_restrictions"), &cfg.DeploymentRestrictions)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("auto_deploy"), &cfg.AutoDeploy)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(cfg.validate()...)
}
