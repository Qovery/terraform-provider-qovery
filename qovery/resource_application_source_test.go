//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/client"
)

const (
	testApplicationID       = "3d5f1c8e-9a2b-4c7d-8e1f-0a9b8c7d6e5f"
	testApplicationStageID  = "8b6a2f4e-1c3d-4e5f-9a7b-2c1d0e9f8a7b"
	testApplicationImage    = "my-org/api"
	testApplicationImageTag = "1.4.0"
)

func TestApplicationSourceConfigValidate(t *testing.T) {
	t.Parallel()

	git := types.ObjectValueMust(map[string]attr.Type{"url": types.StringType}, map[string]attr.Value{"url": types.StringValue(testGitURL)})
	image := types.ObjectValueMust(map[string]attr.Type{"image": types.StringType}, map[string]attr.Value{"image": types.StringValue("set")})
	restrictionType := types.ObjectType{AttrTypes: map[string]attr.Type{"value": types.StringType}}
	restrictions := types.SetValueMust(restrictionType, []attr.Value{
		types.ObjectValueMust(restrictionType.AttrTypes, map[string]attr.Value{"value": types.StringValue("src/")}),
	})

	imageConfig := func(edit func(*applicationSourceConfig)) applicationSourceConfig {
		c := applicationSourceConfig{
			Source:                 image,
			GitRepository:          types.ObjectNull(git.AttributeTypes(context.Background())),
			BuildMode:              types.StringNull(),
			DockerfilePath:         types.StringNull(),
			DockerTargetBuildStage: types.StringNull(),
			BuildSettings:          types.ObjectNull(buildSettingsAttrTypes),
			DeploymentRestrictions: types.SetNull(restrictionType),
			AutoDeploy:             types.BoolNull(),
		}
		if edit != nil {
			edit(&c)
		}
		return c
	}
	gitConfig := func(edit func(*applicationSourceConfig)) applicationSourceConfig {
		return imageConfig(func(c *applicationSourceConfig) {
			c.Source = types.ObjectNull(image.AttributeTypes(context.Background()))
			c.GitRepository = git
			if edit != nil {
				edit(c)
			}
		})
	}

	testCases := []struct {
		TestName    string
		Config      applicationSourceConfig
		ExpectError string
	}{
		{TestName: "git_repository_alone", Config: gitConfig(nil)},
		{TestName: "git_repository_with_its_build_attributes", Config: gitConfig(func(c *applicationSourceConfig) {
			c.BuildMode = types.StringValue("DOCKER")
			c.DockerfilePath = types.StringValue("Dockerfile")
			c.DockerTargetBuildStage = types.StringValue("runtime")
			c.DeploymentRestrictions = restrictions
			c.AutoDeploy = types.BoolValue(true)
		})},
		{TestName: "unknown_git_repository_alone", Config: gitConfig(func(c *applicationSourceConfig) {
			c.GitRepository = types.ObjectUnknown(git.AttributeTypes(context.Background()))
		})},
		{TestName: "source_image_alone", Config: imageConfig(nil)},
		{TestName: "source_image_with_auto_deploy_false", Config: imageConfig(func(c *applicationSourceConfig) { c.AutoDeploy = types.BoolValue(false) })},
		{TestName: "unknown_source", Config: imageConfig(func(c *applicationSourceConfig) {
			c.Source = types.ObjectUnknown(image.AttributeTypes(context.Background()))
			c.GitRepository = git
		})},
		{TestName: "neither_is_refused", Config: gitConfig(func(c *applicationSourceConfig) {
			c.GitRepository = types.ObjectNull(git.AttributeTypes(context.Background()))
		}), ExpectError: "Missing application source"},
		{TestName: "both_are_refused", Config: imageConfig(func(c *applicationSourceConfig) { c.GitRepository = git }), ExpectError: "Conflicting application source"},
		{TestName: "unknown_git_repository_with_source_image_is_refused", Config: imageConfig(func(c *applicationSourceConfig) {
			c.GitRepository = types.ObjectUnknown(git.AttributeTypes(context.Background()))
		}), ExpectError: "Conflicting application source"},
		{TestName: "docker_build_mode_with_source_image_is_refused", Config: imageConfig(func(c *applicationSourceConfig) { c.BuildMode = types.StringValue("DOCKER") }), ExpectError: "build_mode needs git_repository"},
		{TestName: "dockerfile_path_with_source_image_is_refused", Config: imageConfig(func(c *applicationSourceConfig) { c.DockerfilePath = types.StringValue("Dockerfile") }), ExpectError: "dockerfile_path needs git_repository"},
		{TestName: "docker_target_build_stage_with_source_image_is_refused", Config: imageConfig(func(c *applicationSourceConfig) {
			c.DockerTargetBuildStage = types.StringValue("runtime")
		}), ExpectError: "docker_target_build_stage needs git_repository"},
		{TestName: "build_settings_with_source_image_is_refused", Config: imageConfig(func(c *applicationSourceConfig) {
			c.BuildSettings = types.ObjectUnknown(buildSettingsAttrTypes)
		}), ExpectError: "build_settings needs git_repository"},
		{TestName: "deployment_restrictions_with_source_image_are_refused", Config: imageConfig(func(c *applicationSourceConfig) { c.DeploymentRestrictions = restrictions }), ExpectError: "deployment_restrictions needs git_repository"},
		{TestName: "auto_deploy_true_with_source_image_is_refused", Config: imageConfig(func(c *applicationSourceConfig) { c.AutoDeploy = types.BoolValue(true) }), ExpectError: "auto_deploy needs git_repository"},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			diags := tc.Config.validate()
			if tc.ExpectError == "" {
				assert.False(t, diags.HasError(), "%v", diags)
				return
			}
			require.Equal(t, 1, diags.ErrorsCount(), "%v", diags)
			assert.Equal(t, tc.ExpectError, diags.Errors()[0].Summary())
		})
	}
}

func TestApplicationValidateConfig_RunsSourceValidator(t *testing.T) {
	t.Parallel()

	r := applicationResource{}
	s := testResourceSchema(t, r)
	validate := func(config map[string]tftypes.Value) []*tfprotov6.Diagnostic {
		resp, err := providerserver.NewProtocol6(New("test")())().ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
			TypeName: "qovery_application",
			Config:   testDynamicValue(t, s, testResourceValue(r, config)),
		})
		require.NoError(t, err)
		return resp.Diagnostics
	}

	for _, d := range validate(testImageApplicationConfig(nil)) {
		assert.NotEqual(t, tfprotov6.DiagnosticSeverityError, d.Severity, "%s: %s", d.Summary, d.Detail)
	}

	refused := validate(testImageApplicationConfig(map[string]tftypes.Value{"dockerfile_path": tftypes.NewValue(tftypes.String, "Dockerfile")}))
	require.NotEmpty(t, refused)
	assert.Equal(t, "dockerfile_path needs git_repository", refused[0].Summary)
}

// TestApplicationPlan_GitApplicationFromV1_11_NoDiff plans an unchanged Git configuration against
// the state v1.11.0 wrote, which has no source.
func TestApplicationPlan_GitApplicationFromV1_11_NoDiff(t *testing.T) {
	t.Parallel()

	prior := testGitApplicationState(t)
	assert.True(t, testValueAttributes(t, prior)["source"].IsNull())

	resp := planTestResource(t, applicationResource{}, "qovery_application", prior, testResourceValue(applicationResource{}, testGitApplicationConfig()))

	requireNoPlanErrors(t, resp)
	assert.Empty(t, resp.RequiresReplace)
	assert.True(t, prior.Equal(plannedTestResource(t, applicationResource{}, resp)), "a v1.11.0 Git application planned a change")
}

func TestApplicationPlan_CreateImageApplication(t *testing.T) {
	t.Parallel()

	planned := testValueAttributes(t, planCreateOfImageApplication(t))
	assert.True(t, planned["git_repository"].IsNull())
	assert.True(t, planned["build_mode"].IsNull(), "build_mode: %s", planned["build_mode"])
	assert.Equal(t, tftypes.NewValue(tftypes.Bool, false), planned["auto_deploy"])
	assert.False(t, planned["id"].IsKnown())
}

func TestApplicationPlan_CreateGitApplication_KeepsDefaults(t *testing.T) {
	t.Parallel()

	r := applicationResource{}
	resp := planTestResource(t, r, "qovery_application", testNullResourceValue(r), testResourceValue(r, testGitApplicationConfig()))
	requireNoPlanErrors(t, resp)

	planned := testValueAttributes(t, plannedTestResource(t, r, resp))
	assert.Equal(t, tftypes.NewValue(tftypes.String, applicationBuildModeDefault), planned["build_mode"])
	assert.Equal(t, tftypes.NewValue(tftypes.Bool, serviceAutoDeployDefault), planned["auto_deploy"])
	assert.True(t, planned["source"].IsNull())
}

// TestApplicationCreateWithImage_ApplyThenPlan_NoDiff replays a create from an image: the API
// answers with source.image, no Git fields and auto_deploy false.
func TestApplicationCreateWithImage_ApplyThenPlan_NoDiff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := applicationResource{}
	s := testResourceSchema(t, r)

	plannedValue := planCreateOfImageApplication(t)
	var plan Application
	diags := tfsdk.Plan{Schema: s, Raw: plannedValue}.Get(ctx, &plan)
	require.False(t, diags.HasError(), diags)

	request, err := plan.toCreateApplicationRequest(nil)
	require.NoError(t, err)
	body := testJSONFields(t, request.ApplicationRequest)
	assert.Equal(t, map[string]any{"image": map[string]any{"registry_id": testRegistryID, "image_name": testApplicationImage, "tag": testApplicationImageTag}}, body["source"])
	for _, field := range []string{"git_repository", "build_mode", "build_settings"} {
		assert.NotContains(t, body, field)
	}
	assert.Nil(t, body["dockerfile_path"])
	assert.Equal(t, false, body["auto_deploy"])

	state := tfsdk.State{Schema: s}
	diags = state.Set(ctx, convertResponseToApplication(ctx, plan, testImageApplicationResponse(testApplicationImageTag)))
	require.False(t, diags.HasError(), diags)
	requireAppliedMatchesPlan(t, plannedValue, state.Raw)

	next := planTestResource(t, r, "qovery_application", state.Raw, testResourceValue(r, testImageApplicationConfig(nil)))
	requireNoPlanErrors(t, next)
	assert.Empty(t, next.RequiresReplace)
	assert.True(t, state.Raw.Equal(plannedTestResource(t, r, next)), "the plan after a create from an image planned a change")
}

func TestApplicationPlan_SwitchGitToImage_IsInPlaceUpdate(t *testing.T) {
	t.Parallel()

	r := applicationResource{}
	resp := planTestResource(t, r, "qovery_application", testGitApplicationState(t), testResourceValue(r, testImageApplicationConfig(nil)))

	requireNoPlanErrors(t, resp)
	assert.Empty(t, resp.RequiresReplace)
	planned := testValueAttributes(t, plannedTestResource(t, r, resp))
	assert.Equal(t, tftypes.NewValue(tftypes.String, testApplicationID), planned["id"])
	assert.Equal(t, tftypes.NewValue(tftypes.String, "api.internal"), planned["internal_host"])
	assert.True(t, planned["git_repository"].IsNull())
	assert.True(t, planned["build_mode"].IsNull(), "build_mode: %s", planned["build_mode"])
	assert.Equal(t, tftypes.NewValue(tftypes.Bool, false), planned["auto_deploy"])
	assert.False(t, planned["built_in_environment_variables"].IsKnown(), "the switch changes the Git built-in variables")
}

func TestApplicationPlan_SwitchImageToGit_IsInPlaceUpdate(t *testing.T) {
	t.Parallel()

	r := applicationResource{}
	resp := planTestResource(t, r, "qovery_application", testImageApplicationState(t), testResourceValue(r, testGitApplicationConfig()))

	requireNoPlanErrors(t, resp)
	assert.Empty(t, resp.RequiresReplace)
	planned := testValueAttributes(t, plannedTestResource(t, r, resp))
	assert.Equal(t, tftypes.NewValue(tftypes.String, testApplicationID), planned["id"])
	assert.True(t, planned["source"].IsNull())
	assert.Equal(t, tftypes.NewValue(tftypes.String, applicationBuildModeDefault), planned["build_mode"])
	assert.Equal(t, tftypes.NewValue(tftypes.Bool, serviceAutoDeployDefault), planned["auto_deploy"])
}

func TestApplicationPlan_ImageTagChange_IsInPlaceUpdate(t *testing.T) {
	t.Parallel()

	r := applicationResource{}
	config := testImageApplicationConfig(map[string]tftypes.Value{"source": testApplicationImageSourceValue("1.5.0")})
	resp := planTestResource(t, r, "qovery_application", testImageApplicationState(t), testResourceValue(r, config))

	requireNoPlanErrors(t, resp)
	assert.Empty(t, resp.RequiresReplace)
	planned := testValueAttributes(t, plannedTestResource(t, r, resp))
	assert.Equal(t, tftypes.NewValue(tftypes.String, testApplicationID), planned["id"])
	assert.Equal(t, tftypes.NewValue(tftypes.Bool, false), planned["auto_deploy"])
}

func TestApplicationToUpdateRequest_Source(t *testing.T) {
	t.Parallel()

	read := testApplicationFrom
	gitState := func(t *testing.T) Application {
		t.Helper()
		app := read(t, testGitApplicationState(t))
		app.BuildSettings = buildSettingsFromQovery(qovery.NewBuildSettings())
		return app
	}
	imageState := func(t *testing.T) Application { return read(t, testImageApplicationState(t)) }
	gitPlan := func(t *testing.T) Application { t.Helper(); return read(t, testGitApplicationState(t)) }
	imagePlan := func(t *testing.T) Application { t.Helper(); return read(t, testImageApplicationState(t)) }
	imageSource := map[string]any{"image": map[string]any{"registry_id": testRegistryID, "image_name": testApplicationImage, "tag": testApplicationImageTag}}

	testCases := []struct {
		TestName     string
		Plan         func(*testing.T) Application
		State        func(*testing.T) Application
		ExpectSource any
		ExpectGit    bool
		ExpectBody   string
		ExpectSwitch bool
	}{
		{TestName: "git_edit_sends_the_v1_11_0_body", Plan: gitPlan, State: gitState, ExpectGit: true, ExpectBody: testGitApplicationEditBodyV1_11_0},
		{TestName: "switch_to_image_sends_source_image", Plan: imagePlan, State: gitState, ExpectSource: imageSource, ExpectSwitch: true},
		{TestName: "image_edit_sends_source_image", Plan: imagePlan, State: imageState, ExpectSource: imageSource},
		{TestName: "switch_back_to_git_sends_source_git_repository", Plan: gitPlan, State: imageState, ExpectSwitch: true, ExpectSource: map[string]any{
			"git_repository": map[string]any{
				"url":                       testGitURL,
				"branch":                    "main",
				"root_path":                 "/",
				"git_token_id":              nil,
				"provider":                  "GITHUB",
				"dockerfile_path":           "Dockerfile",
				"docker_target_build_stage": nil,
			},
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			request, err := tc.Plan(t).toUpdateApplicationRequest(tc.State(t), nil)
			require.NoError(t, err)
			assert.Equal(t, tc.ExpectSwitch, request.SwitchesSource)

			body := testJSONFields(t, request.ApplicationEditRequest)
			assert.Equal(t, tc.ExpectSource, body["source"])
			assert.Equal(t, tc.ExpectGit, body["git_repository"] != nil, "git_repository: %v", body["git_repository"])
			if tc.ExpectSource != nil {
				assert.NotContains(t, body, "build_settings", "the API refuses build_settings next to source")
			}
			if tc.ExpectBody != "" {
				raw, err := json.Marshal(request.ApplicationEditRequest)
				require.NoError(t, err)
				assert.JSONEq(t, tc.ExpectBody, string(raw))
			}
		})
	}
}

// testGitApplicationEditBodyV1_11_0 is the body v1.11.0 sends for the Git edit of
// TestApplicationToUpdateRequest_Source, generated by that release's toUpdateApplicationRequest.
const testGitApplicationEditBodyV1_11_0 = `{
  "annotations_groups": [],
  "arguments": [],
  "auto_deploy": true,
  "auto_preview": false,
  "build_mode": "DOCKER",
  "build_settings": {
    "cpu_max_in_milli": 4000,
    "disable_buildkit_cache": false,
    "ephemeral_storage_in_gib": null,
    "ram_max_in_gib": 8,
    "skip_git_submodules": false,
    "timeout_max_sec": 1800
  },
  "cpu": 500,
  "docker_target_build_stage": null,
  "dockerfile_path": "Dockerfile",
  "ephemeral_storage_in_gib": 0,
  "git_repository": {
    "branch": "main",
    "git_token_id": null,
    "provider": "GITHUB",
    "root_path": "/",
    "url": "https://github.com/acme/api.git"
  },
  "healthchecks": {"liveness_probe": null, "readiness_probe": null, "startup_probe": null},
  "icon_uri": "app://qovery-console/application",
  "labels_groups": [],
  "max_running_instances": 1,
  "memory": 512,
  "min_running_instances": 1,
  "name": "api",
  "ports": [],
  "storage": []
}`

// TestApplicationSwitchKeepingAutoPreview_AppliedMatchesPlan replays a switch to an image that keeps
// auto_preview = true: the update sends it, flagged as a switch, and the state stored from the
// edit that re-applied it matches the plan.
func TestApplicationSwitchKeepingAutoPreview_AppliedMatchesPlan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := applicationResource{}
	s := testResourceSchema(t, r)

	stateAttrs := testValueAttributes(t, testGitApplicationState(t))
	stateAttrs["auto_preview"] = tftypes.NewValue(tftypes.Bool, true)
	prior := tftypes.NewValue(testResourceType(r), stateAttrs)
	config := testImageApplicationConfig(map[string]tftypes.Value{"auto_preview": tftypes.NewValue(tftypes.Bool, true)})
	resp := planTestResource(t, r, "qovery_application", prior, testResourceValue(r, config))
	requireNoPlanErrors(t, resp)
	plannedValue := plannedTestResource(t, r, resp)

	plan := testApplicationFrom(t, plannedValue)
	request, err := plan.toUpdateApplicationRequest(testApplicationFrom(t, prior), nil)
	require.NoError(t, err)
	assert.True(t, request.SwitchesSource)
	assert.Equal(t, new(true), request.ApplicationEditRequest.AutoPreview)

	reapplied := testImageApplicationResponse(testApplicationImageTag)
	reapplied.ApplicationResponse.AutoPreview = new(true)
	state := tfsdk.State{Schema: s}
	diags := state.Set(ctx, convertResponseToApplication(ctx, plan, reapplied))
	require.False(t, diags.HasError(), diags)
	requireAppliedMatchesPlan(t, plannedValue, state.Raw)
	assert.Equal(t, tftypes.NewValue(tftypes.Bool, true), testValueAttributes(t, state.Raw)["auto_preview"])
}

func TestConvertResponseToApplication_ImageSource(t *testing.T) {
	t.Parallel()

	prior := testApplicationFrom(t, testGitApplicationState(t))
	app := convertResponseToApplication(context.Background(), prior, testImageApplicationResponse("1.5.0"))

	assert.Nil(t, app.GitRepository)
	require.NotNil(t, app.Source)
	require.NotNil(t, app.Source.Image)
	assert.Equal(t, types.StringValue(testRegistryID), app.Source.Image.RegistryID)
	assert.Equal(t, types.StringValue(testApplicationImage), app.Source.Image.ImageName)
	assert.Equal(t, types.StringValue("1.5.0"), app.Source.Image.Tag)
	assert.True(t, app.BuildMode.IsNull())
	assert.True(t, app.DockerfilePath.IsNull())
	assert.True(t, app.DockerTargetBuildStage.IsNull())
	assert.Equal(t, types.BoolValue(false), app.AutoDeploy)
}

// TestApplicationDataSource_ReadsImageSource stores an image application with the data source
// schema, which shares the Application model.
func TestApplicationDataSource_ReadsImageSource(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var schemaResp datasource.SchemaResponse
	applicationDataSource{}.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError())

	var config Application
	dataSourceType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	diags := tfsdk.Config{Schema: schemaResp.Schema, Raw: testObjectValue(dataSourceType, nil)}.Get(ctx, &config)
	require.False(t, diags.HasError(), diags)
	app := convertResponseToApplication(ctx, config, testImageApplicationResponse(testApplicationImageTag))
	app.Secrets = secretsForDataSource(app.Secrets)

	state := tfsdk.State{Schema: schemaResp.Schema}
	diags = state.Set(ctx, app)
	require.False(t, diags.HasError(), diags)

	var tag types.String
	require.False(t, state.GetAttribute(ctx, path.Root("source").AtName("image").AtName("tag"), &tag).HasError())
	assert.Equal(t, types.StringValue(testApplicationImageTag), tag)
}

// TestApplicationImport_BothShapes replays an import: the read starts from a state with only the
// id, then the matching configuration plans no change to what the application runs.
func TestApplicationImport_BothShapes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := applicationResource{}
	s := testResourceSchema(t, r)

	gitResponse := testImageApplicationResponse("")
	gitResponse.ApplicationResponse.Source = nil
	gitResponse.ApplicationResponse.AutoDeploy = new(true)
	gitResponse.ApplicationResponse.BuildMode = qovery.BUILDMODEENUM_DOCKER.Ptr()
	gitResponse.ApplicationResponse.DockerfilePath = *qovery.NewNullableString(new("Dockerfile"))
	gitResponse.ApplicationResponse.GitRepository = &qovery.ApplicationGitRepository{
		Url:      testGitURL,
		Branch:   new("main"),
		RootPath: new("/"),
		Provider: qovery.GITPROVIDERENUM_GITHUB,
	}

	testCases := []struct {
		TestName string
		Response *client.ApplicationResponse
		Config   map[string]tftypes.Value
	}{
		{TestName: "image_application", Response: testImageApplicationResponse(testApplicationImageTag), Config: testImageApplicationConfig(nil)},
		{TestName: "git_application", Response: gitResponse, Config: testGitApplicationConfig()},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			importedID := testResourceValue(r, map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, testApplicationID)})
			imported := convertResponseToApplication(ctx, testApplicationFrom(t, importedID), tc.Response)
			state := tfsdk.State{Schema: s}
			diags := state.Set(ctx, imported)
			require.False(t, diags.HasError(), diags)

			resp := planTestResource(t, r, "qovery_application", state.Raw, testResourceValue(r, tc.Config))
			requireNoPlanErrors(t, resp)
			assert.Empty(t, resp.RequiresReplace)
			stored := testValueAttributes(t, state.Raw)
			planned := testValueAttributes(t, plannedTestResource(t, r, resp))
			for _, name := range []string{"source", "git_repository", "build_mode", "dockerfile_path", "auto_deploy"} {
				assert.True(t, stored[name].Equal(planned[name]), "%s: imported %s, planned %s", name, stored[name], planned[name])
			}
		})
	}
}

func TestJobPlan_SwitchBetweenImageAndDocker_IsInPlaceUpdate(t *testing.T) {
	t.Parallel()

	r := jobResource{}
	jobType := testResourceType(r)
	sourceType := jobType.AttributeTypes["source"].(tftypes.Object)
	imageType := sourceType.AttributeTypes["image"].(tftypes.Object)
	dockerType := sourceType.AttributeTypes["docker"].(tftypes.Object)
	gitType := dockerType.AttributeTypes["git_repository"].(tftypes.Object)

	imageSource := tftypes.NewValue(sourceType, map[string]tftypes.Value{
		"image": tftypes.NewValue(imageType, map[string]tftypes.Value{
			"registry_id": tftypes.NewValue(tftypes.String, testRegistryID),
			"name":        tftypes.NewValue(tftypes.String, testApplicationImage),
			"tag":         tftypes.NewValue(tftypes.String, testApplicationImageTag),
		}),
		"docker": tftypes.NewValue(dockerType, nil),
	})
	dockerSource := tftypes.NewValue(sourceType, map[string]tftypes.Value{
		"image": tftypes.NewValue(imageType, nil),
		"docker": testObjectValue(dockerType, map[string]tftypes.Value{
			"dockerfile_path": tftypes.NewValue(tftypes.String, "Dockerfile"),
			"git_repository": testObjectValue(gitType, map[string]tftypes.Value{
				"url":       tftypes.NewValue(tftypes.String, testGitURL),
				"branch":    tftypes.NewValue(tftypes.String, "main"),
				"root_path": tftypes.NewValue(tftypes.String, "/"),
			}),
		}),
	})
	job := func(source tftypes.Value, computed bool) tftypes.Value {
		attrs := map[string]tftypes.Value{
			"environment_id": tftypes.NewValue(tftypes.String, testEnvironmentID),
			"name":           tftypes.NewValue(tftypes.String, "migrate"),
			"source":         source,
		}
		if computed {
			attrs["id"] = tftypes.NewValue(tftypes.String, testApplicationID)
		}
		return testResourceValue(r, attrs)
	}

	for name, sources := range map[string][2]tftypes.Value{
		"image_to_docker": {imageSource, dockerSource},
		"docker_to_image": {dockerSource, imageSource},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp := planTestResource(t, r, "qovery_job", job(sources[0], true), job(sources[1], false))
			requireNoPlanErrors(t, resp)
			assert.Empty(t, resp.RequiresReplace)
			planned := testValueAttributes(t, plannedTestResource(t, r, resp))
			assert.Equal(t, tftypes.NewValue(tftypes.String, testApplicationID), planned["id"])
		})
	}
}

// testApplicationFrom decodes a qovery_application value, as Read and Update get it from Terraform.
func testApplicationFrom(t *testing.T, value tftypes.Value) Application {
	t.Helper()
	var app Application
	diags := tfsdk.State{Schema: testResourceSchema(t, applicationResource{}), Raw: value}.Get(context.Background(), &app)
	require.False(t, diags.HasError(), diags)
	return app
}

func planCreateOfImageApplication(t *testing.T) tftypes.Value {
	t.Helper()
	r := applicationResource{}
	resp := planTestResource(t, r, "qovery_application", testNullResourceValue(r), testResourceValue(r, testImageApplicationConfig(nil)))
	requireNoPlanErrors(t, resp)
	return plannedTestResource(t, r, resp)
}

func testGitApplicationConfig() map[string]tftypes.Value {
	gitType := testResourceType(applicationResource{}).AttributeTypes["git_repository"].(tftypes.Object)
	return map[string]tftypes.Value{
		"environment_id": tftypes.NewValue(tftypes.String, testEnvironmentID),
		"name":           tftypes.NewValue(tftypes.String, "api"),
		"git_repository": testObjectValue(gitType, map[string]tftypes.Value{
			"url":    tftypes.NewValue(tftypes.String, testGitURL),
			"branch": tftypes.NewValue(tftypes.String, "main"),
		}),
		"dockerfile_path": tftypes.NewValue(tftypes.String, "Dockerfile"),
		"healthchecks":    testEmptyHealthchecksValue(),
	}
}

// testGitApplicationState is the state v1.11.0 wrote for testGitApplicationConfig after a refresh:
// the JSON has no source key, and the provider reads it through UpgradeResourceState.
func testGitApplicationState(t *testing.T) tftypes.Value {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id":             testApplicationID,
		"environment_id": testEnvironmentID,
		"name":           "api",
		"icon_uri":       applicationIconURIDefault,
		"git_repository": map[string]any{
			"url":       testGitURL,
			"branch":    "main",
			"root_path": "/",
		},
		"build_mode":             applicationBuildModeDefault,
		"dockerfile_path":        "Dockerfile",
		"cpu":                    applicationCPUDefault,
		"memory":                 applicationMemoryDefault,
		"ephemeral_storage":      serviceEphemeralStorageDefault,
		"min_running_instances":  applicationMinRunningInstancesDefault,
		"max_running_instances":  applicationMaxRunningInstancesDefault,
		"auto_preview":           applicationAutoPreviewDefault,
		"auto_deploy":            serviceAutoDeployDefault,
		"is_skipped":             false,
		"deployment_stage_id":    testApplicationStageID,
		"advanced_settings_json": "{}",
		"internal_host":          "api.internal",
		"healthchecks":           map[string]any{},
	})
	require.NoError(t, err)

	resp, err := providerserver.NewProtocol6(New("test")())().UpgradeResourceState(context.Background(), &tfprotov6.UpgradeResourceStateRequest{
		TypeName: "qovery_application",
		Version:  2,
		RawState: &tfprotov6.RawState{JSON: raw},
	})
	require.NoError(t, err)
	for _, d := range resp.Diagnostics {
		require.NotEqual(t, tfprotov6.DiagnosticSeverityError, d.Severity, "%s: %s", d.Summary, d.Detail)
	}
	state, err := resp.UpgradedState.Unmarshal(testResourceType(applicationResource{}))
	require.NoError(t, err)
	return state
}

func testImageApplicationConfig(overrides map[string]tftypes.Value) map[string]tftypes.Value {
	config := map[string]tftypes.Value{
		"environment_id": tftypes.NewValue(tftypes.String, testEnvironmentID),
		"name":           tftypes.NewValue(tftypes.String, "api"),
		"source":         testApplicationImageSourceValue(testApplicationImageTag),
		"healthchecks":   testEmptyHealthchecksValue(),
	}
	for name, value := range overrides {
		config[name] = value
	}
	return config
}

// testImageApplicationState is the state after the create of testImageApplicationConfig.
func testImageApplicationState(t *testing.T) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	s := testResourceSchema(t, applicationResource{})

	var plan Application
	diags := tfsdk.Plan{Schema: s, Raw: planCreateOfImageApplication(t)}.Get(ctx, &plan)
	require.False(t, diags.HasError(), diags)
	state := tfsdk.State{Schema: s}
	diags = state.Set(ctx, convertResponseToApplication(ctx, plan, testImageApplicationResponse(testApplicationImageTag)))
	require.False(t, diags.HasError(), diags)
	return state.Raw
}

func testApplicationImageSourceValue(tag string) tftypes.Value {
	sourceType := testResourceType(applicationResource{}).AttributeTypes["source"].(tftypes.Object)
	imageType := sourceType.AttributeTypes["image"].(tftypes.Object)
	return tftypes.NewValue(sourceType, map[string]tftypes.Value{
		"image": tftypes.NewValue(imageType, map[string]tftypes.Value{
			"registry_id": tftypes.NewValue(tftypes.String, testRegistryID),
			"image_name":  tftypes.NewValue(tftypes.String, testApplicationImage),
			"tag":         tftypes.NewValue(tftypes.String, tag),
		}),
	})
}

// testImageApplicationResponse is what the API returns for an application with source.image: no
// Git fields, and auto_deploy stored false.
func testImageApplicationResponse(tag string) *client.ApplicationResponse {
	return &client.ApplicationResponse{
		ApplicationResponse: &qovery.Application{
			Id:                  testApplicationID,
			Environment:         qovery.ReferenceObject{Id: testEnvironmentID},
			Name:                "api",
			IconUri:             applicationIconURIDefault,
			Cpu:                 new(int32(applicationCPUDefault)),
			Memory:              new(int32(applicationMemoryDefault)),
			MinRunningInstances: new(int32(applicationMinRunningInstancesDefault)),
			MaxRunningInstances: new(int32(applicationMaxRunningInstancesDefault)),
			AutoPreview:         new(applicationAutoPreviewDefault),
			AutoDeploy:          new(false),
			Source: &qovery.ContainerSourceResponse{
				ContainerSourceResponseOneOf: &qovery.ContainerSourceResponseOneOf{
					Image: qovery.ContainerSource{
						ImageName: testApplicationImage,
						Tag:       tag,
						Registry:  qovery.ContainerRegistryProviderDetailsResponse{Id: testRegistryID},
					},
				},
			},
		},
		ApplicationDeploymentStageID: testApplicationStageID,
		ApplicationInternalHost:      "api.internal",
		AdvancedSettingsJson:         "{}",
	}
}

// testJSONFields returns the fields a request body sends.
func testJSONFields(t *testing.T, request any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(request)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(raw, &fields))
	return fields
}

func testResourceSchema(t *testing.T, r resource.Resource) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	require.False(t, resp.Diagnostics.HasError())
	return resp.Schema
}

func testResourceType(r resource.Resource) tftypes.Object {
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
}

func testNullResourceValue(r resource.Resource) tftypes.Value {
	return tftypes.NewValue(testResourceType(r), nil)
}

// testResourceValue builds a value of the resource from attrs, every other attribute null.
func testResourceValue(r resource.Resource, attrs map[string]tftypes.Value) tftypes.Value {
	return testObjectValue(testResourceType(r), attrs)
}

// testObjectValue builds an object from attrs, every other attribute null.
func testObjectValue(objectType tftypes.Object, attrs map[string]tftypes.Value) tftypes.Value {
	values := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, attrType := range objectType.AttributeTypes {
		if value, ok := attrs[name]; ok {
			values[name] = value
		} else {
			values[name] = tftypes.NewValue(attrType, nil)
		}
	}
	return tftypes.NewValue(objectType, values)
}

func planTestResource(t *testing.T, r resource.Resource, typeName string, prior, config tftypes.Value) *tfprotov6.PlanResourceChangeResponse {
	t.Helper()
	s := testResourceSchema(t, r)
	resp, err := providerserver.NewProtocol6(New("test")())().PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName:         typeName,
		PriorState:       testDynamicValue(t, s, prior),
		ProposedNewState: testDynamicValue(t, s, testProposedNewState(s.Attributes, prior, config)),
		Config:           testDynamicValue(t, s, config),
	})
	require.NoError(t, err)
	return resp
}

func plannedTestResource(t *testing.T, r resource.Resource, resp *tfprotov6.PlanResourceChangeResponse) tftypes.Value {
	t.Helper()
	require.NotNil(t, resp.PlannedState)
	planned, err := resp.PlannedState.Unmarshal(testResourceType(r))
	require.NoError(t, err)
	return planned
}
