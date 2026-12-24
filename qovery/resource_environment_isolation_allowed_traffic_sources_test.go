//go:build integration && !unit

package qovery_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/qovery/qovery-client-go"
)

const allowedTrafficSourcesResourceName = "qovery_environment_isolation_allowed_traffic_sources.test"

var (
	allowedTrafficSourceOfEnvironment  = `{ kind = "ENVIRONMENT", id = qovery_environment.source.id }`
	allowedTrafficSourceOfEnvironment2 = `{ kind = "ENVIRONMENT", id = qovery_environment.source_2.id }`
	allowedTrafficSourceOfProject      = `{ kind = "PROJECT", id = qovery_project.source.id }`
	uuidPattern                        = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`
)

// A1: an empty list needs no added entry, so it runs whether adding entries is open or not.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesEmptyList(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources-empty"
	var environmentID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:           testAccAllowedTrafficSourcesConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(allowedTrafficSourcesResourceName, "id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttrPair(allowedTrafficSourcesResourceName, "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr(allowedTrafficSourcesResourceName, "sources.#", "0"),
					testAccCaptureResourceID("qovery_environment.test", &environmentID),
				),
			},
			{
				ResourceName:      allowedTrafficSourcesResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccAllowedTrafficSourcesBaseConfig(testName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(allowedTrafficSourcesResourceName, plancheck.ResourceActionDestroy),
					},
				},
				Check: testAccCheckAllowedTrafficSourcesCount(&environmentID, 0),
			},
		},
	})
}

// A2: refusals at plan time create nothing.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesRefusedAtPlan(t *testing.T) {
	t.Parallel()
	environmentID := uuid.NewString()

	tooMany := make([]string, 0, 51)
	for range 51 {
		tooMany = append(tooMany, fmt.Sprintf(`{ kind = "PROJECT", id = "%s" }`, uuid.NewString()))
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllowedTrafficSourcesLiteralConfig(environmentID, tooMany...),
				PlanOnly:    true,
				ExpectError: wrapTolerantRegexp(`at most 50 elements, got: 51`),
			},
			{
				Config:      testAccAllowedTrafficSourcesLiteralConfig(environmentID, `{ kind = "PROJECT", id = "staging" }`),
				PlanOnly:    true,
				ExpectError: wrapTolerantRegexp(`Invalid UUID`),
			},
			{
				Config:      testAccAllowedTrafficSourcesLiteralConfig(environmentID, fmt.Sprintf(`{ kind = "CLUSTER", id = "%s" }`, uuid.NewString())),
				PlanOnly:    true,
				ExpectError: wrapTolerantRegexp(`string value must be one of [ENVIRONMENT, PROJECT], got: CLUSTER`),
			},
			{
				Config:      testAccAllowedTrafficSourcesLiteralConfig(environmentID, fmt.Sprintf(`{ kind = "ENVIRONMENT", id = "%s" }`, environmentID)),
				PlanOnly:    true,
				ExpectError: wrapTolerantRegexp(`Environment ` + environmentID + ` can't be its own allowed traffic source`),
			},
		},
	})
}

// A3: the environment itself, with its id known only at apply time. Terraform validates the
// configuration again once the id is known, so the provider refuses the entry before any request.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesSelfReferenceAtApply(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources-self"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config:      testAccAllowedTrafficSourcesConfig(testName, `{ kind = "ENVIRONMENT", id = qovery_environment.test.id }`),
				ExpectError: regexp.MustCompile(`Environment\s+` + uuidPattern + `\s+can't\s+be\s+its\s+own\s+allowed\s+traffic\s+source`),
			},
		},
	})
}

// G1, G2, G3, G4 and G9 on one environment: they add entries, so they skip until adding is open.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesLifecycle(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources"
	var environmentID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config: testAccAllowedTrafficSourcesConfig(testName),
				Check:  testAccCaptureResourceID("qovery_environment.test", &environmentID),
			},
			// G1: one environment and one project.
			{
				PreConfig:        func() { testAccSkipUntilAddingAllowedTrafficSourcesIsOpen(t, environmentID) },
				Config:           testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfEnvironment, allowedTrafficSourceOfProject),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(allowedTrafficSourcesResourceName, "sources.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(allowedTrafficSourcesResourceName, "sources.*.id", "qovery_environment.source", "id"),
					resource.TestCheckTypeSetElemAttrPair(allowedTrafficSourcesResourceName, "sources.*.id", "qovery_project.source", "id"),
					testAccCheckAllowedTrafficSourcesMatchState(allowedTrafficSourcesResourceName),
				),
			},
			// G1: the same entries reordered plan nothing.
			{
				Config: testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfProject, allowedTrafficSourceOfEnvironment),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// G2: one entry added and one removed; the state equals Qovery's list.
			{
				Config:           testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfProject, allowedTrafficSourceOfEnvironment2),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(allowedTrafficSourcesResourceName, "sources.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(allowedTrafficSourcesResourceName, "sources.*.id", "qovery_environment.source_2", "id"),
					testAccCheckAllowedTrafficSourcesMatchState(allowedTrafficSourcesResourceName),
				),
			},
			// G3: a change made outside Terraform shows in the plan, and the apply restores the config.
			{
				PreConfig: func() {
					if err := testAccSetAllowedTrafficSourcesOutOfBand(environmentID, nil); err != nil {
						t.Fatal(err)
					}
				},
				Config: testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfProject, allowedTrafficSourceOfEnvironment2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(allowedTrafficSourcesResourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckAllowedTrafficSourcesCount(&environmentID, 2),
			},
			// G4: import of a non-empty list.
			{
				ResourceName:      allowedTrafficSourcesResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// G9: removing the resource while the environment stays empties the list.
			{
				Config: testAccAllowedTrafficSourcesBaseConfig(testName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(allowedTrafficSourcesResourceName, plancheck.ResourceActionDestroy),
					},
				},
				Check: testAccCheckAllowedTrafficSourcesCount(&environmentID, 0),
			},
		},
	})
}

// G5: two environments allow each other in one configuration.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesMutualEnvironments(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources-mutual"
	var environmentID string

	mutual := func(withEntries bool) string {
		toSource, toTest := "", ""
		if withEntries {
			toSource = allowedTrafficSourceOfEnvironment
			toTest = `{ kind = "ENVIRONMENT", id = qovery_environment.test.id }`
		}
		return fmt.Sprintf(`
%s

resource "qovery_environment_isolation_allowed_traffic_sources" "test" {
  environment_id = qovery_environment.test.id
  sources        = [%s]
}

resource "qovery_environment_isolation_allowed_traffic_sources" "source" {
  environment_id = qovery_environment.source.id
  sources        = [%s]
}
`, testAccAllowedTrafficSourcesBaseConfig(testName), toSource, toTest)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config: mutual(false),
				Check:  testAccCaptureResourceID("qovery_environment.test", &environmentID),
			},
			{
				PreConfig:        func() { testAccSkipUntilAddingAllowedTrafficSourcesIsOpen(t, environmentID) },
				Config:           mutual(true),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemAttrPair(allowedTrafficSourcesResourceName, "sources.*.id", "qovery_environment.source", "id"),
					resource.TestCheckTypeSetElemAttrPair("qovery_environment_isolation_allowed_traffic_sources.source", "sources.*.id", "qovery_environment.test", "id"),
				),
			},
		},
	})
}

// G6: a source environment deleted outside Terraform and referenced through its resource. Qovery
// drops the entry with the source; Terraform recreates the source and adds the new id.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesDeletedSource(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources-deleted"
	var environmentID, sourceID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config: testAccAllowedTrafficSourcesConfig(testName),
				Check:  testAccCaptureResourceID("qovery_environment.test", &environmentID),
			},
			{
				PreConfig: func() { testAccSkipUntilAddingAllowedTrafficSourcesIsOpen(t, environmentID) },
				Config:    testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfEnvironment),
				Check:     testAccCaptureResourceID("qovery_environment.source", &sourceID),
			},
			{
				PreConfig: func() {
					if err := testAccDeleteEnvironmentOutOfBand(sourceID); err != nil {
						t.Fatal(err)
					}
				},
				Config:           testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfEnvironment),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(allowedTrafficSourcesResourceName, "sources.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(allowedTrafficSourcesResourceName, "sources.*.id", "qovery_environment.source", "id"),
				),
			},
		},
	})
}

// G7: Create on an environment whose list was set outside Terraform fails with "import it", and
// writes nothing.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesCreateOverAnExistingList(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources-existing"
	var environmentID, sourceID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config: testAccAllowedTrafficSourcesBaseConfig(testName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceID("qovery_environment.test", &environmentID),
					testAccCaptureResourceID("qovery_environment.source", &sourceID),
				),
			},
			{
				PreConfig: func() {
					testAccSkipUntilAddingAllowedTrafficSourcesIsOpen(t, environmentID)
					if err := testAccSetAllowedTrafficSourcesOutOfBand(environmentID, []qovery.AllowedTrafficSourceRequest{{Kind: qovery.ALLOWEDTRAFFICSOURCEKIND_ENVIRONMENT, Id: sourceID}}); err != nil {
						t.Fatal(err)
					}
				},
				Config:      testAccAllowedTrafficSourcesConfig(testName, allowedTrafficSourceOfProject),
				ExpectError: wrapTolerantRegexp(`already holds 1 allowed traffic sources, which differ from the 1 in the configuration, and nothing was written`),
			},
			{
				Config: testAccAllowedTrafficSourcesBaseConfig(testName),
				Check:  testAccCheckAllowedTrafficSourcesHold(&environmentID, &sourceID),
			},
		},
	})
}

// G8: a source that doesn't exist fails, naming its kind and id.
func TestAcc_EnvironmentIsolationAllowedTrafficSourcesUnknownSource(t *testing.T) {
	t.Parallel()
	testName := "environment-allowed-traffic-sources-unknown"
	var environmentID string
	missing := uuid.NewString()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryEnvironmentDestroy("qovery_environment.test"),
		Steps: []resource.TestStep{
			{
				Config: testAccAllowedTrafficSourcesConfig(testName),
				Check:  testAccCaptureResourceID("qovery_environment.test", &environmentID),
			},
			{
				PreConfig:   func() { testAccSkipUntilAddingAllowedTrafficSourcesIsOpen(t, environmentID) },
				Config:      testAccAllowedTrafficSourcesConfig(testName, fmt.Sprintf(`{ kind = "ENVIRONMENT", id = "%s" }`, missing)),
				ExpectError: wrapTolerantRegexp(`ENVIRONMENT ` + missing + `: SOURCE_NOT_FOUND`),
			},
		},
	})
}

// testAccAllowedTrafficSourcesBaseConfig declares the environment under test and the sources it
// may list: two environments of its cluster and a second project.
func testAccAllowedTrafficSourcesBaseConfig(testName string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment" "source" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name       = "%s-source"
}

resource "qovery_environment" "source_2" {
  cluster_id = "%s"
  project_id = qovery_project.test.id
  name       = "%s-source-2"
}

resource "qovery_project" "source" {
  organization_id = "%s"
  name            = "%s-source"
}
`, testAccEnvironmentDefaultConfig(testName), getTestClusterID(), generateTestName(testName), getTestClusterID(), generateTestName(testName), getTestOrganizationID(), generateTestName(testName))
}

func testAccAllowedTrafficSourcesConfig(testName string, sources ...string) string {
	return fmt.Sprintf(`
%s

resource "qovery_environment_isolation_allowed_traffic_sources" "test" {
  environment_id = qovery_environment.test.id
  sources = [
%s  ]
}
`, testAccAllowedTrafficSourcesBaseConfig(testName), allowedTrafficSourcesEntries(sources))
}

func testAccAllowedTrafficSourcesLiteralConfig(environmentID string, sources ...string) string {
	return fmt.Sprintf(`
resource "qovery_environment_isolation_allowed_traffic_sources" "test" {
  environment_id = "%s"
  sources = [
%s  ]
}
`, environmentID, allowedTrafficSourcesEntries(sources))
}

// wrapTolerantRegexp matches text, whatever line breaks Terraform puts between its words.
func wrapTolerantRegexp(text string) *regexp.Regexp {
	return regexp.MustCompile(strings.Join(strings.Fields(regexp.QuoteMeta(text)), `\s+`))
}

func allowedTrafficSourcesEntries(sources []string) string {
	var entries strings.Builder
	for _, s := range sources {
		entries.WriteString("    " + s + ",\n")
	}
	return entries.String()
}

// testAccSkipUntilAddingAllowedTrafficSourcesIsOpen skips the test while Qovery refuses added
// entries with NOT_AVAILABLE_YET. It PUTs the environment as its own only source: Qovery always
// refuses that with a 400 and saves nothing.
func testAccSkipUntilAddingAllowedTrafficSourcesIsOpen(t *testing.T, environmentID string) {
	t.Helper()
	if environmentID == "" {
		t.Fatal("environment id was not captured from state")
	}

	_, resp, _ := qoveryAPIClient.EnvironmentNetworkAPI.
		EditEnvironmentAllowedTrafficSources(context.Background(), environmentID).
		EnvironmentAllowedTrafficSourcesRequest(qovery.EnvironmentAllowedTrafficSourcesRequest{
			Sources: []qovery.AllowedTrafficSourceRequest{{Kind: qovery.ALLOWEDTRAFFICSOURCEKIND_ENVIRONMENT, Id: environmentID}},
		}).
		Execute()
	if resp == nil {
		t.Fatal("the allowed traffic sources probe got no response from Qovery")
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("the allowed traffic sources probe expected a 400, got %d", resp.StatusCode)
	}

	codes := allowedTrafficSourcesErrorCodes(resp)
	if slices.Contains(codes, "NOT_AVAILABLE_YET") {
		t.Skip("Qovery doesn't take added allowed traffic sources yet (NOT_AVAILABLE_YET): this test runs once it does")
	}
	if !slices.Contains(codes, "SELF_REFERENCE") {
		t.Fatalf("the allowed traffic sources probe expected SELF_REFERENCE, got %v", codes)
	}
}

// allowedTrafficSourcesErrorCodes reads only the codes of a 400, never printing the body.
func allowedTrafficSourcesErrorCodes(resp *http.Response) []string {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}
	var body struct {
		Errors []struct {
			Code string `json:"code"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return nil
	}
	codes := make([]string, 0, len(body.Errors))
	for _, e := range body.Errors {
		codes = append(codes, e.Code)
	}
	return codes
}

// testAccSetAllowedTrafficSourcesOutOfBand replaces the list through the API, the way the Qovery
// Console does.
func testAccSetAllowedTrafficSourcesOutOfBand(environmentID string, sources []qovery.AllowedTrafficSourceRequest) error {
	if environmentID == "" {
		return fmt.Errorf("environment id was not captured from state")
	}
	if sources == nil {
		sources = []qovery.AllowedTrafficSourceRequest{}
	}
	_, resp, _ := qoveryAPIClient.EnvironmentNetworkAPI.
		EditEnvironmentAllowedTrafficSources(context.Background(), environmentID).
		EnvironmentAllowedTrafficSourcesRequest(qovery.EnvironmentAllowedTrafficSourcesRequest{Sources: sources}).
		Execute()
	if resp == nil || resp.StatusCode >= 300 {
		return fmt.Errorf("failed to set the allowed traffic sources of environment %s out of band", environmentID)
	}
	return nil
}

func testAccGetAllowedTrafficSourceIDs(environmentID string) ([]string, error) {
	list, resp, _ := qoveryAPIClient.EnvironmentNetworkAPI.GetEnvironmentAllowedTrafficSources(context.Background(), environmentID).Execute()
	if resp == nil || resp.StatusCode >= 300 || list == nil {
		return nil, fmt.Errorf("failed to read the allowed traffic sources of environment %s", environmentID)
	}
	ids := make([]string, 0, len(list.Sources))
	for _, s := range list.Sources {
		ids = append(ids, s.Id)
	}
	return ids, nil
}

func testAccCheckAllowedTrafficSourcesCount(environmentID *string, want int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		ids, err := testAccGetAllowedTrafficSourceIDs(*environmentID)
		if err != nil {
			return err
		}
		if len(ids) != want {
			return fmt.Errorf("environment %s has %d allowed traffic sources, want %d", *environmentID, len(ids), want)
		}
		return nil
	}
}

func testAccCheckAllowedTrafficSourcesHold(environmentID *string, sourceID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		ids, err := testAccGetAllowedTrafficSourceIDs(*environmentID)
		if err != nil {
			return err
		}
		if len(ids) != 1 || ids[0] != *sourceID {
			return fmt.Errorf("environment %s holds %v, want only the source set out of band", *environmentID, ids)
		}
		return nil
	}
}

// testAccCheckAllowedTrafficSourcesMatchState compares the ids in the state with Qovery's list.
func testAccCheckAllowedTrafficSourcesMatchState(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", resourceName)
		}
		var inState []string
		for key, value := range rs.Primary.Attributes {
			if strings.HasPrefix(key, "sources.") && strings.HasSuffix(key, ".id") {
				inState = append(inState, value)
			}
		}
		inQovery, err := testAccGetAllowedTrafficSourceIDs(rs.Primary.Attributes["environment_id"])
		if err != nil {
			return err
		}
		slices.Sort(inState)
		slices.Sort(inQovery)
		if !slices.Equal(inState, inQovery) {
			return fmt.Errorf("the state holds %v, Qovery holds %v", inState, inQovery)
		}
		return nil
	}
}

// testAccDeleteEnvironmentOutOfBand deletes the environment through the API and waits until it
// answers 404.
func testAccDeleteEnvironmentOutOfBand(environmentID string) error {
	if environmentID == "" {
		return fmt.Errorf("environment id was not captured from state")
	}
	resp, _ := qoveryAPIClient.EnvironmentMainCallsAPI.DeleteEnvironment(context.Background(), environmentID).Execute()
	if resp == nil || resp.StatusCode >= 300 {
		return fmt.Errorf("failed to delete environment %s out of band", environmentID)
	}

	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		_, resp, _ := qoveryAPIClient.EnvironmentMainCallsAPI.GetEnvironment(context.Background(), environmentID).Execute()
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil
		}
		time.Sleep(10 * time.Second)
	}
	return fmt.Errorf("environment %s still exists 10 minutes after its deletion", environmentID)
}
