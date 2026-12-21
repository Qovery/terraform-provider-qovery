//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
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
				),
			},
			{
				Config:      testAccEnvironmentNetworkIsolationStatusDataSourceConfig("00000000-0000-0000-0000-000000000000"),
				ExpectError: regexp.MustCompile(`Error on environment network isolation status read`),
			},
		},
	})
}

func testAccEnvironmentNetworkIsolationStatusDataSourceConfig(environmentID string) string {
	return fmt.Sprintf(`
data "qovery_environment_network_isolation_status" "test" {
  environment_id = "%s"
}
`, environmentID,
	)
}
