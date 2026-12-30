//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/brianvoe/gofakeit/v6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_ApplicationDataSource(t *testing.T) {
	t.Parallel()
	testName := "application-data-source"
	customDomain := gofakeit.DomainName()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
			testAccQoveryApplicationDestroy("qovery_application.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccApplicationDataSourceConfig(testName, customDomain),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_application.test", "id", "qovery_application.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_application.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("data.qovery_application.test", "icon_uri", "app://qovery-console/application"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "git_repository.url", applicationRepositoryURL),
					resource.TestCheckResourceAttr("data.qovery_application.test", "git_repository.branch", applicationBranch),
					resource.TestCheckResourceAttr("data.qovery_application.test", "git_repository.root_path", "/"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "build_mode", "DOCKER"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "dockerfile_path", "Dockerfile"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "cpu", "500"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "memory", "512"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "min_running_instances", "1"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "max_running_instances", "1"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "auto_preview", "false"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "auto_deploy", "false"),
					resource.TestCheckNoResourceAttr("data.qovery_application.test", "storage.0"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "ports.0.internal_port", "8000"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "ports.0.external_port", "443"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "ports.0.publicly_accessible", "true"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "ports.0.protocol", "HTTP"),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_application.test", "environment_variables.*", map[string]string{
						"key":   "MY_TERRAFORM_APPLICATION_VARIABLE",
						"value": "MY_TERRAFORM_APPLICATION_VARIABLE_VALUE",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_application.test", "secrets.*", map[string]string{
						"key": "MY_TERRAFORM_APPLICATION_SECRET",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("data.qovery_application.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
					resource.TestCheckResourceAttr("data.qovery_application.test", "custom_domains.0.domain", customDomain),
					resource.TestMatchResourceAttr("data.qovery_application.test", "custom_domains.0.validation_domain", regexp.MustCompile(`.+`)),
					resource.TestCheckTypeSetElemAttrPair("qovery_application.test", "custom_domains.*.validation_domain", "data.qovery_application.test", "custom_domains.0.validation_domain"),
					resource.TestCheckResourceAttr("data.qovery_application.test", "custom_domains.0.status", "VALIDATION_PENDING"),
					resource.TestCheckResourceAttrSet("qovery_application.test", "external_host"),
					resource.TestCheckResourceAttrPair("data.qovery_application.test", "external_host", "qovery_application.test", "external_host"),
					resource.TestMatchResourceAttr("data.qovery_application.test", "internal_host", regexp.MustCompile(`^app-z`)),
					resource.TestCheckResourceAttrPair("data.qovery_application.test", "internal_host", "qovery_application.test", "internal_host"),
					testAccCheckAdvancedSettingsJSON("data.qovery_application.test", "build.timeout_max_sec", 1700),
					resource.TestCheckResourceAttr("data.qovery_application.test", "build_settings.timeout_max_sec", "1700"),
				),
			},
		},
	})
}

func testAccApplicationDataSourceConfig(testName string, customDomain string) string {
	return fmt.Sprintf(`
%s

resource "qovery_application" "test" {
  environment_id        = qovery_environment.test.id
  name                  = "%s"
  build_mode            = "DOCKER"
  dockerfile_path       = "Dockerfile"
  cpu                   = 500
  memory                = 512
  min_running_instances = 1
  max_running_instances = 1
  auto_deploy           = false
  auto_preview          = false
  git_repository = {
    url          = "%s"
    branch       = "%s"
    git_token_id = "%s"
  }
  ports = [{
    internal_port       = 8000
    external_port       = 443
    protocol            = "HTTP"
    publicly_accessible = true
    is_default          = true
  }]
  environment_variables = [{
    key   = "MY_TERRAFORM_APPLICATION_VARIABLE"
    value = "MY_TERRAFORM_APPLICATION_VARIABLE_VALUE"
  }]
  secrets = [{
    key   = "MY_TERRAFORM_APPLICATION_SECRET"
    value = "MY_TERRAFORM_APPLICATION_SECRET_VALUE"
  }]
  custom_domains = [{
    domain               = "%s"
    generate_certificate = false
  }]
  healthchecks           = {}
  advanced_settings_json = jsonencode({ "build.timeout_max_sec" : 1700 })
}

data "qovery_application" "test" {
  id = qovery_application.test.id
}
`, testAccEnvironmentDefaultConfig(testName), generateTestName(testName), applicationRepositoryURL, applicationBranch, getTestQoverySandboxGitTokenID(), customDomain,
	)
}
