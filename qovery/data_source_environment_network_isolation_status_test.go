//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAcc_EnvironmentNetworkIsolationStatusDataSource(t *testing.T) {
	t.Parallel()
	testName := "network-isolation-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentNetworkIsolationStatusDataSourceConfig(testName, "false", "qovery_environment.test.id"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_environment_network_isolation_status.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_environment_network_isolation_status.test", "isolated", "false"),
					resource.TestCheckResourceAttr("data.qovery_environment_network_isolation_status.test", "state", "NOT_APPLIED"),
					resource.TestCheckResourceAttr("data.qovery_environment_network_isolation_status.test", "reason", "ISOLATION_OFF"),
				),
			},
			{
				Config:           testAccEnvironmentNetworkIsolationStatusDataSourceConfig(testName, "true", "qovery_environment.test.id"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_environment_network_isolation_status.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_environment_network_isolation_status.test", "isolated", "true"),
					testAccCheckNeverDeployedIsolationStatus("data.qovery_environment_network_isolation_status.test"),
				),
			},
			{
				Config:      testAccEnvironmentNetworkIsolationStatusDataSourceConfig(testName, "true", `"00000000-0000-0000-0000-000000000000"`),
				ExpectError: regexp.MustCompile(`Error on environment network isolation status read`),
			},
		},
	})
}

// testAccCheckNeverDeployedIsolationStatus accepts the state and reason pairs the API gives an
// environment that turns isolation on and was never deployed, whatever the cluster supports.
func testAccCheckNeverDeployedIsolationStatus(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in state", name)
		}
		state := rs.Primary.Attributes["state"]
		reason := rs.Primary.Attributes["reason"]

		switch state + "/" + reason {
		case "PENDING_REDEPLOY/NEVER_DEPLOYED", "NOT_APPLIED/CLUSTER_NOT_SUPPORTED", "NOT_APPLIED/KILL_SWITCH_ON":
			return nil
		}
		return fmt.Errorf("state and reason of an environment never deployed: got %s/%s", state, reason)
	}
}

func testAccEnvironmentNetworkIsolationStatusDataSourceConfig(testName string, isolated string, environmentID string) string {
	return fmt.Sprintf(`
%s

data "qovery_environment_network_isolation_status" "test" {
  environment_id = %s
}
`, testAccEnvironmentDefaultConfigWithIsolated(testName, isolated), environmentID,
	)
}
