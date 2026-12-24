resource "qovery_environment_isolation_allowed_traffic_sources" "my_allowed_traffic_sources" {
  environment_id = qovery_environment.my_environment.id

  # Sources whose pods may open connections to the environment while it is isolated.
  sources = [
    {
      kind = "ENVIRONMENT"
      id   = qovery_environment.my_other_environment.id
    },
    {
      kind = "PROJECT"
      id   = qovery_project.my_other_project.id
    },
  ]
}
