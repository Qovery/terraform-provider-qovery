//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_ProjectDataSource(t *testing.T) {
	t.Parallel()
	testName := "project-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryProjectDestroy("qovery_project.test"),
		Steps: []resource.TestStep{
			// Read testing
			{
				Config:           testAccProjectDataSourceConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_project.test", "id", "qovery_project.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_project.test", "organization_id", "qovery_project.test", "organization_id"),
					resource.TestCheckResourceAttrPair("data.qovery_project.test", "name", "qovery_project.test", "name"),
					resource.TestCheckResourceAttrPair("data.qovery_project.test", "description", "qovery_project.test", "description"),
					resource.TestCheckResourceAttr("data.qovery_project.test", "organization_id", getTestOrganizationID()),
					resource.TestCheckResourceAttr("data.qovery_project.test", "name", generateTestName(testName)),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_project.test", "environment_variables.*", map[string]string{
						"key":   "MY_TERRAFORM_PROJECT_VARIABLE",
						"value": "MY_TERRAFORM_PROJECT_VARIABLE_VALUE",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_project.test", "built_in_environment_variables.*", map[string]string{
						"key":   "QOVERY_PROJECT_ID",
						"value": "||Q_PRJ_ID||",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.qovery_project.test", "secrets.*", map[string]string{
						"key": "MY_TERRAFORM_PROJECT_SECRET",
					}),
				),
			},
		},
	})
}

func testAccProjectDataSourceConfig(testName string) string {
	return fmt.Sprintf(`
resource "qovery_project" "test" {
  organization_id = "%s"
  name            = "%s"
  description     = "acceptance test project"
  environment_variables = [{
    key   = "MY_TERRAFORM_PROJECT_VARIABLE"
    value = "MY_TERRAFORM_PROJECT_VARIABLE_VALUE"
  }]
  secrets = [{
    key   = "MY_TERRAFORM_PROJECT_SECRET"
    value = "MY_TERRAFORM_PROJECT_SECRET_VALUE"
  }]
}

data "qovery_project" "test" {
  id = qovery_project.test.id
}
`, getTestOrganizationID(), generateTestName(testName),
	)
}
