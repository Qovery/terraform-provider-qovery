resource "qovery_environment" "my_environment" {
  project_id = qovery_project.my_project.id
  cluster_id = qovery_cluster.my_cluster.id
  name       = "production"
  mode       = "PRODUCTION"

  # Asks Qovery to block new connections from the other environments of the cluster. Removing it
  # keeps the current value: write false to turn isolation off.
  isolated = true

  # Inherited by every service of the environment.
  environment_variables = [
    {
      key   = "APP_ENV"
      value = "production"
    }
  ]
}

# Previews of this environment start on request: when a pull request opens, Qovery comments the
# commands that start the preview. It has an effect only on services with `auto_preview = true`.
resource "qovery_environment" "on_demand_previews" {
  project_id        = qovery_project.my_project.id
  cluster_id        = qovery_cluster.my_cluster.id
  name              = "staging"
  on_demand_preview = true
}

resource "qovery_application" "frontend" {
  environment_id = qovery_environment.on_demand_previews.id
  name           = "frontend"
  auto_preview   = true

  git_repository = {
    url    = "https://github.com/my-org/frontend.git"
    branch = "main"
  }
  dockerfile_path = "Dockerfile"
}

resource "qovery_application" "backend" {
  environment_id = qovery_environment.on_demand_previews.id
  name           = "backend"
  auto_preview   = true

  git_repository = {
    url    = "https://github.com/my-org/backend.git"
    branch = "main"
  }
  dockerfile_path = "Dockerfile"
}
