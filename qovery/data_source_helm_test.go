//go:build integration && !unit

package qovery_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAcc_HelmDataSource(t *testing.T) {
	t.Parallel()
	testName := "helm-data-source"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccQoveryProjectDestroy("qovery_project.test"),
			testAccQoveryEnvironmentDestroy("qovery_environment.test"),
			testAccQoveryHelmRepositoryDestroy("qovery_helm_repository.test"),
			testAccQoveryHelmDestroy("qovery_helm.test"),
		),
		Steps: []resource.TestStep{
			{
				Config:           testAccHelmDataSourceConfig(testName),
				ConfigPlanChecks: testAccEmptyPlanAfterApply,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.qovery_helm.test", "id", "qovery_helm.test", "id"),
					resource.TestCheckResourceAttrPair("data.qovery_helm.test", "environment_id", "qovery_environment.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "name", generateTestName(testName)),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "description", "helm data source description"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "icon_uri", "app://qovery-console/helm"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "arguments.0", "--atomic"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "arguments.1", "--debug"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "arguments.2", "--wait"),
					resource.TestCheckResourceAttrPair("data.qovery_helm.test", "source.helm_repository.helm_repository_id", "qovery_helm_repository.test", "id"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "source.helm_repository.chart_name", "httpbin"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "source.helm_repository.chart_version", "1.0.0"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "values_override.set.test1", "value1"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "values_override.set_string.test2", "value2"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "auto_preview", "false"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "auto_deploy", "false"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "ports.myservice-p80.internal_port", "80"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "ports.myservice-p80.external_port", "443"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "ports.myservice-p80.protocol", "HTTP"),
					resource.TestCheckResourceAttr("data.qovery_helm.test", "ports.myservice-p80.service_name", "myservice"),
				),
			},
		},
	})
}

func testAccHelmDataSourceConfig(testName string) string {
	return fmt.Sprintf(`
%s

%s

resource "qovery_helm" "test" {
  environment_id               = qovery_environment.test.id
  name                         = "%s"
  description                  = "helm data source description"
  allow_cluster_wide_resources = false
  auto_deploy                  = false
  auto_preview                 = false
  arguments                    = ["--atomic", "--debug", "--wait"]
  source = {
    helm_repository = {
      helm_repository_id = qovery_helm_repository.test.id
      chart_name         = "httpbin"
      chart_version      = "1.0.0"
    }
  }
  values_override = {
    set        = { test1 = "value1" }
    set_string = { test2 = "value2" }
    set_json   = {}
  }
  ports = {
    "myservice-p80" = {
      service_name  = "myservice"
      internal_port = 80
      external_port = 443
      protocol      = "HTTP"
    }
  }
}

data "qovery_helm" "test" {
  id = qovery_helm.test.id
}
`,
		testAccEnvironmentDefaultConfig(testName),
		testAccHelmRepositoryConfig(testName, testAccPublicHelmRepositoryURL, "HTTPS"),
		generateTestName(testName),
	)
}
