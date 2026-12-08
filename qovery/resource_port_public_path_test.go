//go:build integration && !unit

package qovery_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/qovery/qovery-client-go"
)

// publicPathPort is a public HTTP port. path and rewrite are omitted from the config when nil.
func publicPathPort(path, rewrite *string) servicePort {
	return servicePort{
		Name:               stringToPtr("web"),
		InternalPort:       80,
		ExternalPort:       int64ToPtr(443),
		PubliclyAccessible: true,
		Protocol:           stringToPtr("HTTP"),
		IsDefault:          boolToPtr(true),
		PublicPath:         path,
		PublicPathRewrite:  rewrite,
	}
}

func checkPortPublicPath(resourceName, path, rewrite string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "ports.0.public_path", path),
	}
	if rewrite == "" {
		checks = append(checks, resource.TestCheckNoResourceAttr(resourceName, "ports.0.public_path_rewrite"))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "ports.0.public_path_rewrite", rewrite))
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

// TestAcc_ApplicationPortPublicPath covers ports.public_path and ports.public_path_rewrite: the
// values round-trip without a diff (the harness plans after each apply), omitting them keeps the
// stored path, a path set through the API survives an unrelated apply, and invalid values fail
// at plan time.
func TestAcc_ApplicationPortPublicPath(t *testing.T) {
	t.Parallel()
	testName := "application-port-public-path"
	const resourceName = "qovery_application.test"
	var applicationID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryApplicationDestroy(resourceName),
		Steps: []resource.TestStep{
			// Invalid values fail at plan time.
			{
				Config: testAccApplicationDefaultConfigWithPorts(testName, []servicePort{{
					InternalPort: 5432, ExternalPort: int64ToPtr(5432), PubliclyAccessible: true, Protocol: stringToPtr("TCP"), PublicPath: stringToPtr("/api"),
				}}),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`publicly accessible HTTP or GRPC port`),
			},
			{
				Config:      testAccApplicationDefaultConfigWithPorts(testName, []servicePort{publicPathPort(stringToPtr("api"), nil)}),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`public_path must start with "/"`),
			},
			{
				Config:      testAccApplicationDefaultConfigWithPorts(testName, []servicePort{publicPathPort(nil, stringToPtr("/"))}),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`public_path_rewrite requires public_path`),
			},
			// Create with a path and a rewrite.
			{
				Config: testAccApplicationDefaultConfigWithPorts(testName, []servicePort{publicPathPort(stringToPtr("/api"), stringToPtr("/"))}),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryApplicationExists(resourceName),
					checkPortPublicPath(resourceName, "/api", "/"),
					testAccCaptureResourceID(resourceName, &applicationID),
				),
			},
			// Omitting both attributes keeps the stored values (documented exception).
			{
				Config: testAccApplicationDefaultConfigWithPorts(testName, []servicePort{publicPathPort(nil, nil)}),
				Check:  checkPortPublicPath(resourceName, "/api", "/"),
			},
			// A path set through the API on a port whose config declares none survives an
			// unrelated change (the added private port).
			{
				PreConfig: func() {
					if err := testAccSetApplicationPortPublicPathOutOfBand(applicationID, "/console"); err != nil {
						t.Fatal(err)
					}
				},
				Config: testAccApplicationDefaultConfigWithPorts(testName, []servicePort{
					publicPathPort(nil, nil),
					{Name: stringToPtr("internal"), InternalPort: 8080, PubliclyAccessible: false},
				}),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPortPublicPath(resourceName, "/console", "/"),
					resource.TestCheckNoResourceAttr(resourceName, "ports.1.public_path"),
				),
			},
			// Setting "/" resets the path; the omitted rewrite keeps its stored value.
			{
				Config: testAccApplicationDefaultConfigWithPorts(testName, []servicePort{publicPathPort(stringToPtr("/"), nil)}),
				Check:  checkPortPublicPath(resourceName, "/", "/"),
			},
			// An empty rewrite removes it and keeps planning no diff.
			{
				Config: testAccApplicationDefaultConfigWithPorts(testName, []servicePort{publicPathPort(stringToPtr("/api"), stringToPtr(""))}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "ports.0.public_path", "/api"),
					resource.TestCheckResourceAttr(resourceName, "ports.0.public_path_rewrite", ""),
				),
			},
			// Import reads the API, which holds no rewrite where the state holds the empty one.
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ports.0.public_path_rewrite"},
			},
		},
	})
}

// TestAcc_ContainerPortPublicPath covers the round trip and the plan-time validation on the
// container resource, which maps ports through the domain layer.
func TestAcc_ContainerPortPublicPath(t *testing.T) {
	t.Parallel()
	testName := "container-port-public-path"
	const resourceName = "qovery_container.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccQoveryContainerDestroy(resourceName),
		Steps: []resource.TestStep{
			{
				Config:      testAccContainerDefaultConfigWithPorts(testName, []servicePort{publicPathPort(nil, stringToPtr("/"))}),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`public_path_rewrite requires public_path`),
			},
			// An existing config with no path fields plans "/" and has no diff.
			{
				Config: testAccContainerDefaultConfigWithPorts(testName, []servicePort{publicPathPort(nil, nil)}),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccQoveryContainerExists(resourceName),
					checkPortPublicPath(resourceName, "/", ""),
				),
			},
			{
				Config: testAccContainerDefaultConfigWithPorts(testName, []servicePort{publicPathPort(stringToPtr("/api"), stringToPtr("/"))}),
				Check:  checkPortPublicPath(resourceName, "/api", "/"),
			},
			{
				Config: testAccContainerDefaultConfigWithPorts(testName, []servicePort{publicPathPort(nil, nil)}),
				Check:  checkPortPublicPath(resourceName, "/api", "/"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// testAccSetApplicationPortPublicPathOutOfBand sets the path of the application's first public
// port through the API, bypassing Terraform, the way the Qovery Console does.
func testAccSetApplicationPortPublicPathOutOfBand(applicationID, publicPath string) error {
	if applicationID == "" {
		return fmt.Errorf("application id was not captured from state")
	}
	ctx := context.Background()
	app, _, err := qoveryAPIClient.ApplicationMainCallsAPI.GetApplication(ctx, applicationID).Execute()
	if err != nil {
		return fmt.Errorf("failed to read application %s: %w", applicationID, err)
	}

	ports := app.GetPorts()
	for i := range ports {
		if ports[i].PubliclyAccessible {
			ports[i].PublicPath = &publicPath
			break
		}
	}
	request := *qovery.NewApplicationEditRequestWithDefaults()
	request.Name = &app.Name
	request.Healthchecks = app.Healthchecks
	request.Ports = ports
	if _, _, err := qoveryAPIClient.ApplicationMainCallsAPI.EditApplication(ctx, applicationID).ApplicationEditRequest(request).Execute(); err != nil {
		return fmt.Errorf("failed to set the port path of application %s out of band: %w", applicationID, err)
	}
	return nil
}
