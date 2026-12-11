//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// jobKedaCronScaler is a KEDA cron scaler: it needs no external system to poll.
const jobKedaCronScaler = `{
        scaler_type = "cron"
        role        = "PRIMARY"
        config_json = jsonencode({
          timezone        = "Etc/UTC"
          start           = "0 0 * * *"
          end             = "5 0 * * *"
          desiredReplicas = "1"
        })
      }`

const jobKedaSettings = `
      min_replica_count             = 1
      successful_jobs_history_limit = 2
      failed_jobs_history_limit     = 3
      scaling_strategy              = "ACCURATE"
      multiple_scalers_calculation  = "SUM"`

func TestAcc_JobKeda(t *testing.T) {
	t.Parallel()
	testName := "job-keda"
	address := "qovery_job.test"
	var jobID string
	var scalerID scalerIDTracker
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryJobDestroy(address),
		Steps: []resource.TestStep{
			// Create a job run by KEDA.
			{
				Config: testAccJobKedaConfig(testName, 4, jobKedaSettings),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryJobExists(address),
					testAccCaptureResourceID(address, &jobID),
					resource.TestCheckResourceAttr(address, "icon_uri", "app://qovery-console/cron-job"),
					resource.TestCheckNoResourceAttr(address, "schedule.lifecycle_type"),
					resource.TestCheckNoResourceAttr(address, "schedule.cronjob.schedule"),
					resource.TestCheckResourceAttr(address, "schedule.keda.command.entrypoint", "/bin/sh"),
					resource.TestCheckResourceAttr(address, "schedule.keda.polling_interval_seconds", "30"),
					resource.TestCheckResourceAttr(address, "schedule.keda.max_replica_count", "4"),
					resource.TestCheckResourceAttr(address, "schedule.keda.min_replica_count", "1"),
					resource.TestCheckResourceAttr(address, "schedule.keda.successful_jobs_history_limit", "2"),
					resource.TestCheckResourceAttr(address, "schedule.keda.failed_jobs_history_limit", "3"),
					resource.TestCheckResourceAttr(address, "schedule.keda.scaling_strategy", "ACCURATE"),
					resource.TestCheckResourceAttr(address, "schedule.keda.multiple_scalers_calculation", "SUM"),
					resource.TestCheckResourceAttr(address, "schedule.keda.scalers.#", "1"),
					resource.TestCheckResourceAttr(address, "schedule.keda.scalers.0.scaler_type", "cron"),
					resource.TestCheckResourceAttr(address, "schedule.keda.scalers.0.enabled", "true"),
					scalerID.record(address, "schedule.keda.scalers.0.id"),
				),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
			},
			// Import records the remote value.
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"advanced_settings_json"},
			},
			// A change made outside Terraform shows as a difference on refresh.
			{
				PreConfig: func() {
					err := testAccEditServiceOutOfBand("/job/"+jobID, func(job map[string]any) {
						if image, ok := jsonObject(job, "source")["image"].(map[string]any); ok {
							if registry, ok := image["registry"].(map[string]any); ok {
								image["registry_id"] = registry["id"]
							}
						}
					}, func(job map[string]any) {
						jsonObject(jsonObject(job, "schedule"), "keda")["max_replica_count"] = 6
					})
					if err != nil {
						t.Fatal(err)
					}
				},
				Config:             testAccJobKedaConfig(testName, 4, jobKedaSettings),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			// Removing the optional settings from the config resets them; the scaler is updated in place.
			{
				Config: testAccJobKedaConfig(testName, 4, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryJobExists(address),
					resource.TestCheckResourceAttr(address, "schedule.keda.max_replica_count", "4"),
					resource.TestCheckNoResourceAttr(address, "schedule.keda.min_replica_count"),
					resource.TestCheckNoResourceAttr(address, "schedule.keda.successful_jobs_history_limit"),
					resource.TestCheckNoResourceAttr(address, "schedule.keda.failed_jobs_history_limit"),
					resource.TestCheckNoResourceAttr(address, "schedule.keda.scaling_strategy"),
					resource.TestCheckNoResourceAttr(address, "schedule.keda.multiple_scalers_calculation"),
					scalerID.unchanged(address, "schedule.keda.scalers.0.id"),
				),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
			},
			// Moving the job to a cron schedule drops its KEDA settings.
			{
				Config: testAccJobKedaToCronConfig(testName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryJobExists(address),
					resource.TestCheckResourceAttr(address, "schedule.cronjob.schedule", "0 0 31 2 *"),
					resource.TestCheckNoResourceAttr(address, "schedule.keda.max_replica_count"),
				),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
			},
		},
	})
}

func TestAcc_JobKedaInvalid(t *testing.T) {
	t.Parallel()
	testName := "job-keda-invalid"
	testCases := []struct {
		TestName    string
		Schedule    string
		ExpectError *regexp.Regexp
	}{
		{
			TestName: "min_replica_count_above_max",
			Schedule: fmt.Sprintf(`keda = {
      command           = {}
      max_replica_count = 1
      min_replica_count = 2
      scalers           = [%s]
    }`, jobKedaCronScaler),
			ExpectError: regexp.MustCompile(`must not exceed\s+schedule.keda.max_replica_count`),
		},
		{
			TestName: "max_replica_count_above_int32",
			Schedule: fmt.Sprintf(`keda = {
      command           = {}
      max_replica_count = 4294967297
      scalers           = [%s]
    }`, jobKedaCronScaler),
			ExpectError: regexp.MustCompile(`must be between\s+1\s+and\s+2147483647`),
		},
		{
			TestName: "keda_with_cronjob",
			Schedule: fmt.Sprintf(`keda = {
      command           = {}
      max_replica_count = 1
      scalers           = [%s]
    }
    cronjob = {
      schedule = "0 0 31 2 *"
      command  = {}
    }`, jobKedaCronScaler),
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		},
		{
			TestName: "no_scaler",
			Schedule: `keda = {
      command           = {}
      max_replica_count = 1
      scalers           = []
    }`,
			ExpectError: regexp.MustCompile(`At least one scaler is required`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { testAccPreCheck(t) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:      testAccJobConfigWithSchedule(testName+"-"+tc.TestName, tc.Schedule),
						PlanOnly:    true,
						ExpectError: tc.ExpectError,
					},
				},
			})
		})
	}
}

func testAccJobKedaConfig(testName string, maxReplicaCount int, settings string) string {
	return testAccJobConfigWithSchedule(testName, fmt.Sprintf(`keda = {
      command = {
        entrypoint = "/bin/sh"
        arguments  = ["-c", "exit 0"]
      }
      max_replica_count = %d%s
      scalers = [%s]
    }`, maxReplicaCount, settings, jobKedaCronScaler))
}

func testAccJobKedaToCronConfig(testName string) string {
	return testAccJobConfigWithSchedule(testName, `cronjob = {
      schedule = "0 0 31 2 *"
      command = {
        entrypoint = "/bin/sh"
        arguments  = ["-c", "exit 0"]
      }
    }`)
}

func testAccJobConfigWithSchedule(testName string, schedule string) string {
	return fmt.Sprintf(`
%s

%s

resource "qovery_job" "test" {
  environment_id = qovery_environment.test.id
  name = "%s"
  cpu = 500
  memory = 512
  max_duration_seconds = 300
  max_nb_restart = 0
  auto_preview = false
  healthchecks = {}
  source = {
    image = {
      registry_id = qovery_container_registry.test.id
      name = "%s"
      tag = "%s"
    }
  }
  schedule = {
    %s
  }
}
`,
		testAccEnvironmentDefaultConfig(testName),
		testAccContainerRegistryDefaultConfig(testName),
		generateTestName(testName),
		containerImageName,
		containerTag,
		schedule,
	)
}
