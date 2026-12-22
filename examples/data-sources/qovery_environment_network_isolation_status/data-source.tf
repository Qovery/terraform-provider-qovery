check "isolation_applied" {
  data "qovery_environment_network_isolation_status" "my_environment" {
    environment_id = "<environment_id>"
  }

  assert {
    condition     = data.qovery_environment_network_isolation_status.my_environment.state == "APPLIED"
    error_message = "Network isolation is ${data.qovery_environment_network_isolation_status.my_environment.state}: ${coalesce(data.qovery_environment_network_isolation_status.my_environment.reason, "no reason given")}."
  }
}
