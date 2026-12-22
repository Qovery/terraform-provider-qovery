resource "qovery_environment_isolation_open_ports" "my_open_ports" {
  environment_id = qovery_environment.my_environment.id

  # A port that isn't public, opened to callers outside the environment while it is isolated.
  ports = [
    {
      service_id = qovery_container.my_git_container.id
      port       = 8080
      protocol   = "TCP"
    },
  ]
}
