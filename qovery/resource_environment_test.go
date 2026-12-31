//go:build integration && !unit

package qovery_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
)

func TestAcc_Environment(t *testing.T) {
	t.Parallel()
	testName := "environment"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccEnvironmentDefaultConfig(
					testName,
				),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variables.0"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secrets.0"),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Check Import
			{
				ResourceName:      "qovery_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// A malformed reference to a Qovery entity fails at plan time, before any API call.
func TestAcc_EnvironmentInvalidClusterID(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectDefaultConfig("environment-invalid-cluster-id") + fmt.Sprintf(`
resource "qovery_environment" "test" {
  cluster_id = "my-cluster"
  project_id = qovery_project.test.id
  name       = "%s"
}
`, generateTestName("environment-invalid-cluster-id")),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`cluster_id\s+must\s+be\s+the\s+UUID\s+of\s+a\s+Qovery\s+entity`),
			},
		},
	})
}

func TestAcc_EnvironmentWithEnvironmentVariables(t *testing.T) {
	t.Parallel()
	testName := "environment-with-environment-variables"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccEnvironmentDefaultConfigWithEnvironmentVariablesAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key1": "",
					},
					map[string]string{},
					map[string]string{},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secrets.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variables.*", map[string]string{
						"key":   "key1",
						"value": "",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Update environment variable
			{
				Config: testAccEnvironmentDefaultConfigWithEnvironmentVariablesAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key1": "value1-updated",
					},
					map[string]string{
						"key1_alias": "key1",
					},
					map[string]string{
						"environment_variable": "override value",
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secrets.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variables.*", map[string]string{
						"key":   "key1",
						"value": "value1-updated",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_aliases.*", map[string]string{
						"key":   "key1_alias",
						"value": "key1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_overrides.*", map[string]string{
						"key":   "environment_variable",
						"value": "override value",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Add environment variable
			{
				Config: testAccEnvironmentDefaultConfigWithEnvironmentVariablesAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key1": "value1",
						"key2": "value2",
					},
					map[string]string{
						"key1_alias": "key1",
					},
					map[string]string{
						"environment_variable": "override value update",
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secrets.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variables.*", map[string]string{
						"key":   "key1",
						"value": "value1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variables.*", map[string]string{
						"key":   "key2",
						"value": "value2",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_aliases.*", map[string]string{
						"key":   "key1_alias",
						"value": "key1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_overrides.*", map[string]string{
						"key":   "environment_variable",
						"value": "override value update",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Delete environment variable
			{
				Config: testAccEnvironmentDefaultConfigWithEnvironmentVariablesAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key2": "value2",
					},
					map[string]string{},
					map[string]string{},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secrets.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variables.*", map[string]string{
						"key":   "key2",
						"value": "value2",
					}),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variable_aliases.0"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variable_overrides.0"),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Check Import
			{
				ResourceName:      "qovery_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAcc_EnvironmentWithSecrets(t *testing.T) {
	t.Parallel()
	testName := "environment-with-secrets"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccEnvironmentDefaultConfigWithSecretsAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key1": "",
					},
					map[string]string{
						"key1_alias": "key1",
					},
					map[string]string{
						"environment_secret": "override value",
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variables.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secrets.*", map[string]string{
						"key":   "key1",
						"value": "",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_aliases.*", map[string]string{
						"key":   "key1_alias",
						"value": "key1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_overrides.*", map[string]string{
						"key":   "environment_secret",
						"value": "override value",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Update secret
			{
				Config: testAccEnvironmentDefaultConfigWithSecretsAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key1": "value1-updated",
					},
					map[string]string{
						"key1_alias": "key1",
					},
					map[string]string{
						"environment_secret": "override value updated",
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variables.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secrets.*", map[string]string{
						"key":   "key1",
						"value": "value1-updated",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_aliases.*", map[string]string{
						"key":   "key1_alias",
						"value": "key1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_overrides.*", map[string]string{
						"key":   "environment_secret",
						"value": "override value updated",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Add secret
			{
				Config: testAccEnvironmentDefaultConfigWithSecretsAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key1": "value1",
						"key2": "value2",
					},
					map[string]string{
						"key1_alias": "key1",
					},
					map[string]string{
						"environment_secret": "override value updated",
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variables.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secrets.*", map[string]string{
						"key":   "key1",
						"value": "value1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secrets.*", map[string]string{
						"key":   "key2",
						"value": "value2",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_aliases.*", map[string]string{
						"key":   "key1_alias",
						"value": "key1",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_overrides.*", map[string]string{
						"key":   "environment_secret",
						"value": "override value updated",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Delete secret
			{
				Config: testAccEnvironmentDefaultConfigWithSecretsAndAliasesAndOverrides(
					testName,
					map[string]string{
						"key2": "value2",
					},
					map[string]string{
						"key1_alias": "key2",
					},
					map[string]string{
						"environment_secret": "override value updated",
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "DEVELOPMENT"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variables.0"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secrets.*", map[string]string{
						"key":   "key2",
						"value": "value2",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_aliases.*", map[string]string{
						"key":   "key1_alias",
						"value": "key2",
					}),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			{
				ResourceName:            "qovery_environment.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secrets", "secret_aliases", "secret_overrides"},
			},
		},
	})
}

func TestAcc_EnvironmentWithMode(t *testing.T) {
	t.Parallel()
	testName := "environment-with-mode"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			// Create and Read testing with mode
			{
				Config: testAccEnvironmentDefaultConfigWithMode(
					testName,
					"PRODUCTION",
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("qovery_environment.test", "mode", "PRODUCTION"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variables.0"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secrets.0"),
					resource.TestMatchTypeSetElemNestedAttrs("qovery_environment.test", "built_in_environment_variables.*", map[string]*regexp.Regexp{
						"key": regexp.MustCompile(`^QOVERY_`),
					}),
				),
			},
			// Check Import
			{
				ResourceName:      "qovery_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAcc_EnvironmentOnDemandPreview(t *testing.T) {
	t.Parallel()
	testName := "environment-on-demand-preview"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentDefaultConfigWithOnDemandPreview(testName, "true"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "on_demand_preview", "true"),
				),
			},
			// Removing the attribute keeps the current value.
			{
				Config:           testAccEnvironmentDefaultConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "on_demand_preview", "true"),
			},
			{
				Config:           testAccEnvironmentDefaultConfigWithOnDemandPreview(testName, "false"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "on_demand_preview", "false"),
			},
			{
				ResourceName:      "qovery_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// The environment that replaces one with on_demand_preview = true gets false when the attribute is removed.
func TestAcc_EnvironmentOnDemandPreviewResetsOnReplacement(t *testing.T) {
	t.Parallel()
	testName := "environment-on-demand-preview-replace"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentDualProjectConfigWithAttributes(testName, "a", "on_demand_preview = true"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "on_demand_preview", "true"),
			},
			{
				Config: testAccEnvironmentDualProjectConfig(testName, "b"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("qovery_environment.test", plancheck.ResourceActionReplace),
						plancheck.ExpectKnownValue("qovery_environment.test", tfjsonpath.New("on_demand_preview"), knownvalue.Bool(false)),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr("qovery_environment.test", "on_demand_preview", "false"),
			},
		},
	})
}

// An environment created without on_demand_preview gets false.
func TestAcc_EnvironmentOnDemandPreviewDefaultsToFalseOnCreate(t *testing.T) {
	t.Parallel()
	testName := "environment-on-demand-preview-default"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentDefaultConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "on_demand_preview", "false"),
			},
		},
	})
}

func TestAcc_EnvironmentIsolated(t *testing.T) {
	t.Parallel()
	testName := "environment-isolated"
	var environmentID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentDefaultConfigWithIsolated(testName, "false"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "isolated", "false"),
					testAccCaptureResourceID("qovery_environment.test", &environmentID),
				),
			},
			{
				Config:           testAccEnvironmentDefaultConfigWithIsolated(testName, "true"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "isolated", "true"),
			},
			// Removing the attribute keeps the current value.
			{
				Config:           testAccEnvironmentDefaultConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "isolated", "true"),
			},
			// A change made outside Terraform shows on refresh, and the apply writes the config back.
			{
				PreConfig: func() {
					if err := testAccSetEnvironmentIsolatedOutOfBand(environmentID, generateTestName(testName), false); err != nil {
						t.Fatal(err)
					}
				},
				Config: testAccEnvironmentDefaultConfigWithIsolated(testName, "true"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("qovery_environment.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("qovery_environment.test", tfjsonpath.New("isolated"), knownvalue.Bool(true)),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr("qovery_environment.test", "isolated", "true"),
			},
			{
				ResourceName:      "qovery_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccEnvironmentDefaultConfigWithIsolated(testName, "false"),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            resource.TestCheckResourceAttr("qovery_environment.test", "isolated", "false"),
			},
		},
	})
}

// An environment created without isolated takes the cluster's network.isolation.new_environments_isolated.
func TestAcc_EnvironmentIsolatedTakesTheClusterDefault(t *testing.T) {
	t.Parallel()
	testName := "environment-isolated-default"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccEnvironmentDefaultConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check:            testAccCheckEnvironmentIsolatedIsTheClusterDefault("qovery_environment.test"),
			},
		},
	})
}

// testAccCheckEnvironmentIsolatedIsTheClusterDefault compares isolated in state with the test
// cluster's network.isolation.new_environments_isolated.
func testAccCheckEnvironmentIsolatedIsTheClusterDefault(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		settings, resp, err := qoveryAPIClient.ClustersAPI.
			GetClusterAdvancedSettings(context.Background(), getTestOrganizationID(), getTestClusterID()).
			Execute()
		if err != nil || resp.StatusCode >= 400 {
			return fmt.Errorf("failed to read the test cluster's advanced settings: %v", err)
		}
		return resource.TestCheckResourceAttr(resourceName, "isolated", fmt.Sprintf("%t", settings.GetNetworkIsolationNewEnvironmentsIsolated()))(s)
	}
}

// testAccSetEnvironmentIsolatedOutOfBand writes isolated through the API, the way the Qovery
// Console does.
func testAccSetEnvironmentIsolatedOutOfBand(environmentID string, name string, isolated bool) error {
	if environmentID == "" {
		return fmt.Errorf("environment id was not captured from state")
	}
	mode := qovery.CREATEENVIRONMENTMODEENUM_DEVELOPMENT
	_, resp, err := qoveryAPIClient.EnvironmentMainCallsAPI.
		EditEnvironment(context.Background(), environmentID).
		EnvironmentEditRequest(qovery.EnvironmentEditRequest{Name: &name, Mode: &mode, Isolated: &isolated}).
		Execute()
	if err != nil || resp.StatusCode >= 400 {
		return fmt.Errorf("failed to set isolated=%t out of band: %v", isolated, err)
	}
	return nil
}

// Asserts that changing project_id on an existing qovery_environment triggers
// a destroy-and-recreate (new resource ID) rather than an in-place update.
func TestAcc_EnvironmentProjectIDChangeForcesReplacement(t *testing.T) {
	t.Parallel()
	testName := "environment-project-id-replace"

	var originalID string
	captureID := func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["qovery_environment.test"]
		if !ok {
			return fmt.Errorf("environment not found: qovery_environment.test")
		}
		originalID = rs.Primary.ID
		return nil
	}
	assertIDChanged := func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["qovery_environment.test"]
		if !ok {
			return fmt.Errorf("environment not found: qovery_environment.test")
		}
		if rs.Primary.ID == originalID {
			return fmt.Errorf("expected environment to be replaced (new ID), but ID stayed %s — RequiresReplaceIfKnownChange missing on project_id?", originalID)
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config: testAccEnvironmentDualProjectConfig(testName, "a"),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttrPair("qovery_environment.test", "project_id", "qovery_project.a", "id"),
					captureID,
				),
			},
			{
				Config: testAccEnvironmentDualProjectConfig(testName, "b"),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttrPair("qovery_environment.test", "project_id", "qovery_project.b", "id"),
					assertIDChanged,
				),
			},
		},
	})
}

func testAccQoveryEnvironmentExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("environment not found: %s", resourceName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("environment.id not found")
		}

		_, err := qoveryServices.Environment.Get(context.TODO(), rs.Primary.ID)
		if err != nil {
			return err
		}
		return nil
	}
}

func testAccQoveryEnvironmentDestroy(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("environment not found: %s", resourceName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("environment.id not found")
		}

		_, err := qoveryServices.Environment.Get(context.TODO(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("found environment but expected it to be deleted")
		}
		if !apierrors.IsErrNotFound(errors.Cause(err)) {
			return fmt.Errorf("unexpected error checking for deleted environment: %s", err.Error())
		}
		return nil
	}
}

// Declares two projects ("a" and "b") and wires the environment to the one
// named by target.
func testAccEnvironmentDualProjectConfig(testName, target string) string {
	return testAccEnvironmentDualProjectConfigWithAttributes(testName, target, "")
}

func testAccEnvironmentDualProjectConfigWithAttributes(testName, target, attributes string) string {
	return fmt.Sprintf(`
resource "qovery_project" "a" {
  organization_id = "%s"
  name = "%s-a"
}

resource "qovery_project" "b" {
  organization_id = "%s"
  name = "%s-b"
}

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.%s.id
  name = "%s"
  %s
}
`,
		getTestOrganizationID(), generateTestName(testName),
		getTestOrganizationID(), generateTestName(testName),
		getTestClusterID(), target, generateTestName(testName), attributes,
	)
}

func testAccEnvironmentDefaultConfig(testName string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName),
	)
}

func testAccEnvironmentDefaultConfigWithOnDemandPreview(testName string, onDemandPreview string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id        = "%s"
  project_id        = qovery_project.test.id
  name              = "%s"
  on_demand_preview = %s
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName), onDemandPreview,
	)
}

func testAccEnvironmentDefaultConfigWithIsolated(testName string, isolated string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name       = "%s"
  isolated   = %s
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName), isolated,
	)
}

func testAccEnvironmentDefaultConfigWithMode(testName string, mode string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  mode = "%s"
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName), mode,
	)
}

func testAccEnvironmentDefaultConfigWithEnvironmentVariablesAndSecrets(testName string, environmentVariables map[string]string, secrets map[string]string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  environment_variables = %s
  secrets = %s
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName), convertEnvVarsToString(environmentVariables), convertEnvVarsToString(secrets),
	)
}

func testAccEnvironmentDefaultConfigWithEnvironmentVariables(testName string, environmentVariables map[string]string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  environment_variables = %s
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName), convertEnvVarsToString(environmentVariables),
	)
}

func testAccEnvironmentDefaultConfigWithEnvironmentVariablesAndAliasesAndOverrides(
	testName string,
	environmentVariables map[string]string,
	environmentVariableAliases map[string]string,
	environmentVariableOverrides map[string]string,
) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  environment_variables = %s
  environment_variable_aliases = %s
  environment_variable_overrides = %s
}
`,
		testAccProjectDefaultConfigWithEnvironmentVariables(testName, map[string]string{"environment_variable": "simple value"}),
		getTestClusterID(),
		generateTestName(testName),
		convertEnvVarsToString(environmentVariables),
		convertEnvVarsToString(environmentVariableAliases),
		convertEnvVarsToString(environmentVariableOverrides),
	)
}

func testAccEnvironmentDefaultConfigWithSecrets(testName string, secrets map[string]string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  secrets = %s
}
`, testAccProjectDefaultConfig(testName), getTestClusterID(), generateTestName(testName), convertEnvVarsToString(secrets),
	)
}

func testAccEnvironmentDefaultConfigWithSecretsAndAliasesAndOverrides(
	testName string,
	secrets map[string]string,
	secretAliases map[string]string,
	secretOverrides map[string]string,
) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  secrets = %s
  secret_aliases = %s
  secret_overrides = %s
}
`,
		testAccProjectDefaultConfigWithSecrets(testName, map[string]string{"environment_secret": "simple value"}),
		getTestClusterID(),
		generateTestName(testName),
		convertEnvVarsToString(secrets),
		convertEnvVarsToString(secretAliases),
		convertEnvVarsToString(secretOverrides),
	)
}

func testAccEnvironmentDefaultConfigWithEnvVarFiles(
	testName string,
	environmentVariableFiles map[string]fileVar,
) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  environment_variable_files = %s
}
`,
		testAccProjectDefaultConfig(testName),
		getTestClusterID(),
		generateTestName(testName),
		convertFileVarsToString(environmentVariableFiles),
	)
}

func testAccEnvironmentDefaultConfigWithSecretFiles(
	testName string,
	secretFiles map[string]fileVar,
) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "test" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name = "%s"
  secret_files = %s
}
`,
		testAccProjectDefaultConfig(testName),
		getTestClusterID(),
		generateTestName(testName),
		convertFileVarsToString(secretFiles),
	)
}

func TestAcc_EnvironmentWithEnvironmentVariableFiles(t *testing.T) {
	t.Parallel()
	testName := "env-with-env-var-files"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			// Step 1: Create with one env var file
			{
				Config: testAccEnvironmentDefaultConfigWithEnvVarFiles(
					testName,
					map[string]fileVar{
						"config": {key: "APP_CONFIG", value: "config-content", mountPath: "/etc/app/config.yaml"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_files.*", map[string]string{
						"key":        "APP_CONFIG",
						"value":      "config-content",
						"mount_path": "/etc/app/config.yaml",
					}),
				),
			},
			// Step 2: Update value only (mount_path stays the same)
			{
				Config: testAccEnvironmentDefaultConfigWithEnvVarFiles(
					testName,
					map[string]fileVar{
						"config": {key: "APP_CONFIG", value: "updated-content", mountPath: "/etc/app/config.yaml"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_files.*", map[string]string{
						"key":        "APP_CONFIG",
						"value":      "updated-content",
						"mount_path": "/etc/app/config.yaml",
					}),
				),
			},
			// Step 3: Update mount_path (triggers delete+recreate)
			{
				Config: testAccEnvironmentDefaultConfigWithEnvVarFiles(
					testName,
					map[string]fileVar{
						"config": {key: "APP_CONFIG", value: "updated-content", mountPath: "/new/path/config.yaml"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_files.*", map[string]string{
						"key":        "APP_CONFIG",
						"value":      "updated-content",
						"mount_path": "/new/path/config.yaml",
					}),
				),
			},
			// Step 4: Add a second file variable
			{
				Config: testAccEnvironmentDefaultConfigWithEnvVarFiles(
					testName,
					map[string]fileVar{
						"config":  {key: "APP_CONFIG", value: "updated-content", mountPath: "/new/path/config.yaml"},
						"config2": {key: "DB_CONFIG", value: "db-content", mountPath: "/etc/db/config.yaml"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_files.*", map[string]string{
						"key":        "APP_CONFIG",
						"value":      "updated-content",
						"mount_path": "/new/path/config.yaml",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "environment_variable_files.*", map[string]string{
						"key":        "DB_CONFIG",
						"value":      "db-content",
						"mount_path": "/etc/db/config.yaml",
					}),
				),
			},
			// Step 5: Remove all file variables
			{
				Config: testAccEnvironmentDefaultConfigWithEnvVarFiles(
					testName,
					map[string]fileVar{},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "environment_variable_files.0"),
				),
			},
			// Step 6: Import
			{
				ResourceName:      "qovery_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAcc_EnvironmentWithSecretFiles(t *testing.T) {
	t.Parallel()
	testName := "env-with-secret-files"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			// Step 1: Create with one secret file
			{
				Config: testAccEnvironmentDefaultConfigWithSecretFiles(
					testName,
					map[string]fileVar{
						"secret": {key: "API_KEY", value: "secret-value", mountPath: "/usr/local/secrets/api-key"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryProjectExists("qovery_project.test"),
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckResourceAttr("qovery_environment.test", "name", generateTestName(testName)),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_files.*", map[string]string{
						"key":        "API_KEY",
						"value":      "secret-value",
						"mount_path": "/usr/local/secrets/api-key",
					}),
				),
			},
			// Step 2: Update value only (mount_path stays the same)
			{
				Config: testAccEnvironmentDefaultConfigWithSecretFiles(
					testName,
					map[string]fileVar{
						"secret": {key: "API_KEY", value: "new-secret-value", mountPath: "/usr/local/secrets/api-key"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_files.*", map[string]string{
						"key":        "API_KEY",
						"value":      "new-secret-value",
						"mount_path": "/usr/local/secrets/api-key",
					}),
				),
			},
			// Step 3: Update mount_path (triggers delete+recreate)
			{
				Config: testAccEnvironmentDefaultConfigWithSecretFiles(
					testName,
					map[string]fileVar{
						"secret": {key: "API_KEY", value: "new-secret-value", mountPath: "/new/path/api-key"},
					},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckTypeSetElemNestedAttrs("qovery_environment.test", "secret_files.*", map[string]string{
						"key":        "API_KEY",
						"value":      "new-secret-value",
						"mount_path": "/new/path/api-key",
					}),
				),
			},
			// Step 4: Remove all secret files
			{
				Config: testAccEnvironmentDefaultConfigWithSecretFiles(
					testName,
					map[string]fileVar{},
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryEnvironmentExists("qovery_environment.test"),
					resource.TestCheckNoResourceAttr("qovery_environment.test", "secret_files.0"),
				),
			},
			// Step 5: Import
			{
				ResourceName:            "qovery_environment.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret_files"},
			},
		},
	})
}
