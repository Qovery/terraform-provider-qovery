//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_ContainerDataSource(t *testing.T) {
	t.Parallel()
	testName := "container-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
			testAccQoveryContainerDestroy("qovery_container.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccContainerDataSourceConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_container.test", "id", "qovery_container.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_container.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "registry_id", getTestContainerRegistryID()),
					resource.TestCheckResourceAttr("data.qovery_container.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("data.qovery_container.test", "icon_uri", "app://qovery-console/container"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "image_name", containerImageName),
					resource.TestCheckResourceAttr("data.qovery_container.test", "tag", containerTag),
					resource.TestCheckResourceAttr("data.qovery_container.test", "cpu", "500"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "memory", "512"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "min_running_instances", "1"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "max_running_instances", "1"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "auto_preview", "false"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "auto_deploy", "false"),
					resource.TestCheckNoResourceAttr("data.qovery_container.test", "arguments.0"),
					resource.TestCheckResourceAttrSet("qovery_container.test", "storage.0.id"),
					resource.TestCheckResourceAttrPair("data.qovery_container.test", "storage.0.id", "qovery_container.test", "storage.0.id"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "storage.0.type", "FAST_SSD"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "storage.0.size", "1"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "storage.0.mount_point", "/mnt/images"),
					resource.TestCheckResourceAttrSet("qovery_container.test", "ports.0.id"),
					resource.TestCheckResourceAttrPair("data.qovery_container.test", "ports.0.id", "qovery_container.test", "ports.0.id"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "ports.0.name", "default-port"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "ports.0.internal_port", "80"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "ports.0.external_port", "443"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "ports.0.protocol", "HTTP"),
					resource.TestCheckResourceAttr("data.qovery_container.test", "ports.0.publicly_accessible", "true"),
					resource.TestMatchTypeSetElemNestedAttrs("data.qovery_container.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_container.test", "environment_variables.*", map[string]string{
						"key":   "MY_TERRAFORM_CONTAINER_VARIABLE",
						"value": "MY_TERRAFORM_CONTAINER_VARIABLE_VALUE",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_container.test", "secrets.*", map[string]string{
						"key": "MY_TERRAFORM_CONTAINER_SECRET",
					}),
					resource.TestCheckResourceAttrSet("qovery_container.test", "external_host"),
					resource.TestCheckResourceAttrPair("data.qovery_container.test", "external_host", "qovery_container.test", "external_host"),
					resource.TestMatchResourceAttr("data.qovery_container.test", "internal_host", regexp.MustCompile(`^app-z`)),
					resource.TestCheckResourceAttrPair("data.qovery_container.test", "internal_host", "qovery_container.test", "internal_host"),
					testAccCheckAdvancedSettingsJSON("data.qovery_container.test", "network.ingress.proxy_body_size_mb", 101),
				),
			},
		},
	})
}

func testAccContainerDataSourceConfig(testName string) string {
	return fmt.Sprintf(`
%s

resource "qovery_container" "test" {
  environment_id        = qovery_environment.test.id
  registry_id           = "%s"
  name                  = "%s"
  image_name            = "%s"
  tag                   = "%s"
  cpu                   = 500
  memory                = 512
  min_running_instances = 1
  max_running_instances = 1
  auto_deploy           = false
  auto_preview          = false
  storage = [{
    type        = "FAST_SSD"
    size        = 1
    mount_point = "/mnt/images"
  }]
  ports = [{
    name                = "default-port"
    internal_port       = 80
    external_port       = 443
    protocol            = "HTTP"
    publicly_accessible = true
    is_default          = true
  }]
  environment_variables = [{
    key   = "MY_TERRAFORM_CONTAINER_VARIABLE"
    value = "MY_TERRAFORM_CONTAINER_VARIABLE_VALUE"
  }]
  secrets = [{
    key   = "MY_TERRAFORM_CONTAINER_SECRET"
    value = "MY_TERRAFORM_CONTAINER_SECRET_VALUE"
  }]
  healthchecks           = {}
  advanced_settings_json = jsonencode({ "network.ingress.proxy_body_size_mb" : 101 })
}

data "qovery_container" "test" {
  id = qovery_container.test.id
}
`, testAccEnvironmentDefaultConfig(testName), getTestContainerRegistryID(), generateTestName(testName), containerImageName, containerTag,
	)
}
