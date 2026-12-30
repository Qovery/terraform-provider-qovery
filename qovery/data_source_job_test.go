//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_JobDataSource(t *testing.T) {
	t.Parallel()
	testName := "job-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
			testAccQoveryJobDestroy("qovery_job.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccJobDataSourceConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_job.test", "id", "qovery_job.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_job.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("data.qovery_job.test", "icon_uri", "app://qovery-console/cron-job"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "auto_preview", "false"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "auto_deploy", "false"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "cpu", "100"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "memory", "256"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "max_duration_seconds", "300"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "max_nb_restart", "0"),
					resource.TestCheckNoResourceAttr("data.qovery_job.test", "port"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "source.image.registry_id", getTestContainerRegistryID()),
					resource.TestCheckResourceAttr("data.qovery_job.test", "source.image.name", jobImageName),
					resource.TestCheckResourceAttr("data.qovery_job.test", "source.image.tag", jobImageTag),
					resource.TestCheckNoResourceAttr("data.qovery_job.test", "schedule.on_start"),
					resource.TestCheckNoResourceAttr("data.qovery_job.test", "schedule.on_stop"),
					resource.TestCheckNoResourceAttr("data.qovery_job.test", "schedule.on_delete"),
					resource.TestCheckResourceAttr("data.qovery_job.test", "schedule.cronjob.schedule", "*/2 * * * *"),
					resource.TestCheckNoResourceAttr("data.qovery_job.test", "schedule.cronjob.command.entrypoint"),
					resource.TestCheckNoResourceAttr("data.qovery_job.test", "schedule.cronjob.command.arguments.0"),
					resource.TestMatchTypeSetElemNestedAttrs("data.qovery_job.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
					testAccCheckAdvancedSettingsJSON("data.qovery_job.test", "deployment.termination_grace_period_seconds", 61),
					resource.TestCheckResourceAttrSet("data.qovery_job.test", "build_settings.timeout_max_sec"),
				),
			},
		},
	})
}

func testAccJobDataSourceConfig(testName string) string {
	return fmt.Sprintf(`
%s

resource "qovery_job" "test" {
  environment_id       = qovery_environment.test.id
  name                 = "%s"
  cpu                  = 100
  memory               = 256
  max_duration_seconds = 300
  max_nb_restart       = 0
  auto_deploy          = false
  auto_preview         = false
  healthchecks         = {}
  source = {
    image = {
      registry_id = "%s"
      name        = "%s"
      tag         = "%s"
    }
  }
  schedule = {
    cronjob = {
      schedule = "*/2 * * * *"
      command  = {}
    }
  }
  advanced_settings_json = jsonencode({ "deployment.termination_grace_period_seconds" : 61 })
}

data "qovery_job" "test" {
  id = qovery_job.test.id
}
`, testAccEnvironmentDefaultConfig(testName), generateTestName(testName), getTestContainerRegistryID(), jobImageName, jobImageTag,
	)
}
