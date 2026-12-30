//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_DatabaseDataSource(t *testing.T) {
	t.Parallel()
	testName := "database-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
			testAccQoveryDatabaseDestroy("qovery_database.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccDatabaseDataSourceConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_database.test", "id", "qovery_database.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_database.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("data.qovery_database.test", "icon_uri", "app://qovery-console/database"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "type", "REDIS"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "version", "6.2"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "mode", "CONTAINER"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "accessibility", "PRIVATE"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "cpu", "250"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "memory", "256"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "storage", "10"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "port", "6379"),
					resource.TestCheckResourceAttrSet("qovery_database.test", "instance_type"),
					resource.TestCheckResourceAttrPair("data.qovery_database.test", "instance_type", "qovery_database.test", "instance_type"),
					resource.TestCheckResourceAttrPair("data.qovery_database.test", "login", "qovery_database.test", "login"),
					resource.TestCheckResourceAttr("data.qovery_database.test", "external_host", "localhost"),
					resource.TestCheckResourceAttrSet("qovery_database.test", "internal_host"),
					resource.TestCheckResourceAttrPair("data.qovery_database.test", "internal_host", "qovery_database.test", "internal_host"),
					resource.TestCheckResourceAttrSet("qovery_database.test", "password"),
					resource.TestCheckResourceAttrPair("data.qovery_database.test", "password", "qovery_database.test", "password"),
				),
			},
		},
	})
}

func testAccDatabaseDataSourceConfig(testName string) string {
	return fmt.Sprintf(`
%s

resource "qovery_database" "test" {
  environment_id = qovery_environment.test.id
  name           = "%s"
  type           = "REDIS"
  version        = "6.2"
  mode           = "CONTAINER"
  accessibility  = "PRIVATE"
  cpu            = 250
  memory         = 256
  storage        = 10
}

data "qovery_database" "test" {
  id = qovery_database.test.id
}
`, testAccEnvironmentDefaultConfig(testName), generateTestName(testName),
	)
}
