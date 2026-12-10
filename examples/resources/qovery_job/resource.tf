resource "qovery_job" "my_job" {
  environment_id = qovery_environment.my_environment.id
  name           = "my-cron-job"

  schedule = {
    cronjob = {
      schedule = "0 3 * * *"
      command = {
        entrypoint = "/bin/sh"
        arguments  = ["-c", "echo 'Job completed'"]
      }
    }
  }

  source = {
    image = {
      registry_id = qovery_container_registry.my_container_registry.id
      name        = "debian"
      tag         = "stable"
    }
  }

  healthchecks = {}
}

# A job run by KEDA: KEDA polls the queue and starts one job per pending message,
# up to 10 at the same time. The cluster must have KEDA enabled.
resource "qovery_job" "my_keda_job" {
  environment_id = qovery_environment.my_environment.id
  name           = "my-keda-job"

  schedule = {
    keda = {
      command = {
        entrypoint = "/bin/sh"
        arguments  = ["-c", "./consume-one-message.sh"]
      }
      max_replica_count = 10
      scaling_strategy  = "ACCURATE"
      scalers = [
        {
          scaler_type = "rabbitmq"
          role        = "PRIMARY"
          config_yaml = <<-YAML
            metadata:
              queueName: orders
              mode: QueueLength
              value: "1"
          YAML
          trigger_authentication = {
            name        = "rabbitmq-auth"
            config_yaml = <<-YAML
              secretTargetRef:
                - parameter: host
                  name: rabbitmq
                  key: url
            YAML
          }
        }
      ]
    }
  }

  source = {
    image = {
      registry_id = qovery_container_registry.my_container_registry.id
      name        = "my-worker"
      tag         = "1.0.0"
    }
  }

  healthchecks = {}
}
