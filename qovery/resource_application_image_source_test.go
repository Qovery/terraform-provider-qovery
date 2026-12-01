//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const applicationImageSourceAddress = "qovery_application.test"

func TestAcc_ApplicationCreateWithImageSource(t *testing.T) {
	t.Parallel()
	testName := "application-image-source-create"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryApplicationDestroy(applicationImageSourceAddress),
		Steps: []resource.TestStep{
			{
				Config: testAccApplicationImageSourceConfig(testName, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(applicationImageSourceAddress, plancheck.ResourceActionCreate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccApplicationRunsImage(),
			},
			{
				Config:   testAccApplicationImageSourceConfig(testName, ""),
				PlanOnly: true,
			},
			{
				ResourceName:      applicationImageSourceAddress,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// The API refuses the Git build attributes and auto_deploy = true next to an image: the plan does too.
			{
				Config: testAccApplicationImageSourceConfig(testName, `
  dockerfile_path = "Dockerfile"`),
				ExpectError: regexp.MustCompile("dockerfile_path needs git_repository"),
			},
			{
				Config: testAccApplicationImageSourceConfig(testName, `
  auto_deploy = true`),
				ExpectError: regexp.MustCompile("auto_deploy needs git_repository"),
			},
		},
	})
}

func TestAcc_ApplicationSwitchToImageSourceAndBack(t *testing.T) {
	t.Parallel()
	testName := "application-image-source-switch"
	var applicationID string
	sameID := statecheck.CompareValue(compare.ValuesSame())
	// CompareValue checks one recorded value per AddStateValue call, so each step needs its own call.
	keepsID := func() []statecheck.StateCheck {
		return []statecheck.StateCheck{sameID.AddStateValue(applicationImageSourceAddress, tfjsonpath.New("id"))}
	}
	inPlaceUpdate := resource.ConfigPlanChecks{
		PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(applicationImageSourceAddress, plancheck.ResourceActionUpdate)},
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryApplicationDestroy(applicationImageSourceAddress),
		Steps: []resource.TestStep{
			{
				Config:            testAccApplicationGitSourceConfig(testName),
				ConfigPlanChecks:  testAccEmptyPlanAfterApply,
				ConfigStateChecks: keepsID(),
				Check:             testAccApplicationBuildsFromGit(),
			},
			{
				Config:            testAccApplicationImageSourceConfig(testName, ""),
				ConfigPlanChecks:  inPlaceUpdate,
				ConfigStateChecks: keepsID(),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccApplicationRunsImage(),
					testAccCaptureResourceID(applicationImageSourceAddress, &applicationID),
				),
			},
			// A source changed outside Terraform shows as a difference on refresh, and an apply restores it.
			// It switches to Git rather than changing the tag: Qovery refuses a tag the test registry does not hold.
			{
				PreConfig: func() {
					err := testAccEditServiceOutOfBand("/application/"+applicationID, nil, func(application map[string]any) {
						application["source"] = map[string]any{"git_repository": map[string]any{
							"url":             applicationRepositoryURL,
							"branch":          applicationBranch,
							"root_path":       "/",
							"git_token_id":    getTestQoverySandboxGitTokenID(),
							"provider":        "GITHUB",
							"dockerfile_path": "Dockerfile",
						}}
					})
					if err != nil {
						t.Fatal(err)
					}
				},
				Config:             testAccApplicationImageSourceConfig(testName, ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config:            testAccApplicationImageSourceConfig(testName, ""),
				ConfigPlanChecks:  inPlaceUpdate,
				ConfigStateChecks: keepsID(),
				Check:             testAccApplicationRunsImage(),
			},
			{
				ResourceName:      applicationImageSourceAddress,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:            testAccApplicationGitSourceConfig(testName),
				ConfigPlanChecks:  inPlaceUpdate,
				ConfigStateChecks: keepsID(),
				Check:             testAccApplicationBuildsFromGit(),
			},
			{
				Config:   testAccApplicationGitSourceConfig(testName),
				PlanOnly: true,
			},
		},
	})
}

func testAccApplicationRunsImage() resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		testAccQoveryApplicationExists(applicationImageSourceAddress),
		resource.TestCheckResourceAttrPair(applicationImageSourceAddress, "source.image.registry_id", "qovery_container_registry.test", "id"),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "source.image.image_name", containerImageName),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "source.image.tag", containerTag),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "auto_deploy", "false"),
		resource.TestCheckNoResourceAttr(applicationImageSourceAddress, "git_repository.url"),
		resource.TestCheckNoResourceAttr(applicationImageSourceAddress, "build_mode"),
		resource.TestCheckNoResourceAttr(applicationImageSourceAddress, "dockerfile_path"),
	)
}

func testAccApplicationBuildsFromGit() resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		testAccQoveryApplicationExists(applicationImageSourceAddress),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "git_repository.url", applicationRepositoryURL),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "git_repository.branch", applicationBranch),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "build_mode", "DOCKER"),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "dockerfile_path", "Dockerfile"),
		resource.TestCheckResourceAttr(applicationImageSourceAddress, "auto_deploy", "true"),
		resource.TestCheckNoResourceAttr(applicationImageSourceAddress, "source.image.image_name"),
	)
}

func testAccApplicationImageSourceConfig(testName string, attributes string) string {
	return fmt.Sprintf(`
%s

%s

resource "qovery_application" "test" {
  environment_id = qovery_environment.test.id
  name = "%s"
  source = {
    image = {
      registry_id = qovery_container_registry.test.id
      image_name = "%s"
      tag = "%s"
    }
  }%s
  healthchecks = {}
}
`, testAccEnvironmentDefaultConfig(testName), testAccContainerRegistryDefaultConfig(testName), generateTestName(testName), containerImageName, containerTag, attributes,
	)
}

func testAccApplicationGitSourceConfig(testName string) string {
	return fmt.Sprintf(`
%s

%s

resource "qovery_application" "test" {
  environment_id = qovery_environment.test.id
  name = "%s"
  # The registry outlives the Git source: the application runs its image again once switched.
  depends_on = [qovery_container_registry.test]
  git_repository = {
    url = "%s"
    branch = "%s"
    git_token_id = "%s"
  }
  dockerfile_path = "Dockerfile"
  healthchecks = {}
}
`, testAccEnvironmentDefaultConfig(testName), testAccContainerRegistryDefaultConfig(testName), generateTestName(testName), applicationRepositoryURL, applicationBranch, getTestQoverySandboxGitTokenID(),
	)
}
