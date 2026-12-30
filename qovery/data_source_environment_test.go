//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_EnvironmentDataSource(t *testing.T) {
	t.Parallel()
	testName := "environment-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentDataSourceConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_environment.test", "id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_environment.test", "project_id", "qovery_project.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_environment.test", "cluster_id", getTestClusterID()),
					resource.TestCheckResourceAttr("data.qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("data.qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckResourceAttr("data.qovery_environment.test", "isolated", "false"),
					resource.TestCheckResourceAttrSet("data.qovery_environment.test", "isolation_open_ports.#"),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_environment.test", "environment_variables.*", map[string]string{
						"key":   "MY_TERRAFORM_ENVIRONMENT_VARIABLE",
						"value": "MY_TERRAFORM_ENVIRONMENT_VARIABLE_VALUE",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("data.qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_environment.test", "secrets.*", map[string]string{
						"key": "MY_TERRAFORM_ENVIRONMENT_SECRET",
					}),
				),
			},
		},
	})
}

func testAccEnvironmentDataSourceConfig(testName string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name       = "%s"
  mode       = "DEVELOPMENT"
  isolated   = false
  environment_variables = [{
    key   = "MY_TERRAFORM_ENVIRONMENT_VARIABLE"
    value = "MY_TERRAFORM_ENVIRONMENT_VARIABLE_VALUE"
  }]
  secrets = [{
    key   = "MY_TERRAFORM_ENVIRONMENT_SECRET"
    value = "MY_TERRAFORM_ENVIRONMENT_SECRET_VALUE"
  }]
}

data "qovery_environment" "test" {
  id = qovery_environment.test.id
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName),
	)
}
