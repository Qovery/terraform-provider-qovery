resource "qovery_deployment" "my_deployment" {
  environment_id = qovery_environment.my_environment.id
  desired_state  = "RUNNING"

  # To deploy again without changing desired_state, set `version` to a new UUID.

  # Deploy the environment once its services exist and its open ports are set.
  depends_on = [
    qovery_application.my_application,
    qovery_container.my_container,
    qovery_database.my_database,
    qovery_environment_isolation_open_ports.my_open_ports,
  ]
}
