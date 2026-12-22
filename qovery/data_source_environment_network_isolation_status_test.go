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
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccEnvironmentNetworkIsolationStatusDataSourceConfig(getTestEnvironmentID()),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.qovery_environment_network_isolation_status.test", "environment_id", getTestEnvironmentID()),
					resource.TestCheckResourceAttrSet("data.qovery_environment_network_isolation_status.test", "isolated"),
					resource.TestMatchResourceAttr("data.qovery_environment_network_isolation_status.test", "state", regexp.MustCompile(`^(APPLIED|PENDING_REDEPLOY|NOT_APPLIED|UNKNOWN)$`)),
					testAccCheckNetworkIsolationStatusReason("data.qovery_environment_network_isolation_status.test"),
				),
			},
			{
				Config:      testAccEnvironmentNetworkIsolationStatusDataSourceConfig("00000000-0000-0000-0000-000000000000"),
				ExpectError: regexp.MustCompile(`Error on environment network isolation status read`),
			},
		},
	})
}

// testAccCheckNetworkIsolationStatusReason checks the reason against the state, whatever the test
// environment's state is: null or BASE_POLICY_ONLY with APPLIED, set otherwise.
func testAccCheckNetworkIsolationStatusReason(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in state", name)
		}
		state := rs.Primary.Attributes["state"]
		reason, hasReason := rs.Primary.Attributes["reason"]

		if state == "APPLIED" {
			if hasReason && reason != "" && reason != "BASE_POLICY_ONLY" {
				return fmt.Errorf("reason with APPLIED: expected null or BASE_POLICY_ONLY, got %q", reason)
			}
			return nil
		}
		if !regexp.MustCompile(`^[A-Z_]+$`).MatchString(reason) || reason == "BASE_POLICY_ONLY" {
			return fmt.Errorf("reason with %s: expected one of the not-applied reasons, got %q", state, reason)
		}
		return nil
	}
}

func testAccEnvironmentNetworkIsolationStatusDataSourceConfig(environmentID string) string {
	return fmt.Sprintf(`
data "qovery_environment_network_isolation_status" "test" {
  environment_id = "%s"
}
`, environmentID,
	)
}
