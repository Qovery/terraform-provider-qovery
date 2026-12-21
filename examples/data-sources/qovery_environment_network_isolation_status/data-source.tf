check "production_isolation_applied" {
  data "qovery_environment_network_isolation_status" "production" {
    environment_id = qovery_environment.production.id

    depends_on = [qovery_deployment.production]
  }

  assert {
    condition     = data.qovery_environment_network_isolation_status.production.state == "APPLIED"
    error_message = "Network isolation of the production environment is ${data.qovery_environment_network_isolation_status.production.state}: ${coalesce(data.qovery_environment_network_isolation_status.production.reason, "no reason given")}."
  }
}
