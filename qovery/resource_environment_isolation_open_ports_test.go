//go:build integration && !unit

package qovery_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/qovery/qovery-client-go"
)

func TestAcc_EnvironmentIsolationOpenPorts(t *testing.T) {
	t.Parallel()
	testName := "environment-isolation-open-ports"
	var environmentID string
	tcp := `{ service_id = qovery_container.test.id, port = 8080, protocol = "TCP" }`
	udp := `{ service_id = qovery_container.test.id, port = 5353, protocol = "UDP" }`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentIsolationOpenPortsConfig(testName, tcp),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("qovery_environment_isolation_open_ports.test", "id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttrPair("qovery_environment_isolation_open_ports.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("qovery_environment_isolation_open_ports.test", "ports.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment_isolation_open_ports.test", "ports.*", map[string]string{"port": "8080", "protocol": "TCP"}),
					testAccCaptureResourceID("qovery_environment.test", &environmentID),
				),
			},
			{
				Config:           testAccEnvironmentIsolationOpenPortsConfig(testName, tcp, udp),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("qovery_environment_isolation_open_ports.test", "ports.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment_isolation_open_ports.test", "ports.*", map[string]string{"port": "5353", "protocol": "UDP"}),
				),
			},
			// A change made outside Terraform shows on refresh, and the apply writes the config back.
			{
				PreConfig: func() {
					if err := testAccClearEnvironmentOpenPortsOutOfBand(environmentID, generateTestName(testName)); err != nil {
						t.Fatal(err)
					}
				},
				Config: testAccEnvironmentIsolationOpenPortsConfig(testName, tcp, udp),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("qovery_environment_isolation_open_ports.test", plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr("qovery_environment_isolation_open_ports.test", "ports.#", "2"),
			},
			// Import by environment id records the remote list.
			{
				ResourceName:      "qovery_environment_isolation_open_ports.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Removing the resource from the configuration plans its destroy, which clears the list.
			{
				Config: testAccContainerDefaultConfig(testName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("qovery_environment_isolation_open_ports.test", plancheck.ResourceActionDestroy),
					},
				},
				Check: testAccCheckEnvironmentOpenPortsCount(&environmentID, 0),
			},
		},
	})
}

func testAccEnvironmentIsolationOpenPortsConfig(testName string, ports ...string) string {
	entries := ""
	for _, p := range ports {
		entries += "    " + p + ",\n"
	}
	return fmt.Sprintf(`
%s

resource "qovery_environment_isolation_open_ports" "test" {
  environment_id = qovery_environment.test.id
  ports = [
%s  ]
}
`, testAccContainerDefaultConfig(testName), entries)
}

// testAccClearEnvironmentOpenPortsOutOfBand clears the list through the API, the way the Qovery
// Console does.
func testAccClearEnvironmentOpenPortsOutOfBand(environmentID string, name string) error {
	if environmentID == "" {
		return fmt.Errorf("environment id was not captured from state")
	}
	mode := qovery.CREATEENVIRONMENTMODEENUM_DEVELOPMENT
	_, resp, err := qoveryAPIClient.EnvironmentMainCallsAPI.
		EditEnvironment(context.Background(), environmentID).
		EnvironmentEditRequest(qovery.EnvironmentEditRequest{Name: &name, Mode: &mode, IsolationOpenPorts: []qovery.EnvironmentNetworkIsolationOpenPort{}}).
		Execute()
	if err != nil || resp.StatusCode >= 400 {
		return fmt.Errorf("failed to clear the open ports out of band: %v", err)
	}
	return nil
}

func testAccCheckEnvironmentOpenPortsCount(environmentID *string, want int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		env, resp, err := qoveryAPIClient.EnvironmentMainCallsAPI.GetEnvironment(context.Background(), *environmentID).Execute()
		if err != nil || resp.StatusCode >= 400 {
			return fmt.Errorf("failed to read environment %s: %v", *environmentID, err)
		}
		if got := len(env.IsolationOpenPorts); got != want {
			return fmt.Errorf("environment %s has %d open ports, want %d", *environmentID, got, want)
		}
		return nil
	}
}
