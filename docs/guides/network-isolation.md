---
page_title: "Network isolation - Qovery Provider"
subcategory: ""
description: |-
  How to isolate an environment from the other environments of its cluster, and the cluster settings that control isolation.
---

# Network isolation

An isolated environment takes no new connections from the other environments of its cluster. Qovery applies an ingress NetworkPolicy to the environment's namespace: its own services, Qovery's gateway and Qovery's metrics still reach it, and its outgoing traffic is untouched.

## Isolating an environment

`isolated` on `qovery_environment` turns isolation on or off:

```terraform
resource "qovery_environment" "production" {
  project_id = qovery_project.my_project.id
  cluster_id = qovery_cluster.my_cluster.id
  name       = "production"
  mode       = "PRODUCTION"
  isolated   = true
}
```

- When `isolated` is omitted, Qovery takes the cluster's `network.isolation.new_environments_isolated` once, when it creates the environment. The plan shows `(known after apply)` until then, and the state records the value Qovery chose.
- Removing `isolated` from the configuration keeps the current value. Write `isolated = false` to turn isolation off.
- Clones and preview environments copy `isolated` from their source.
- The `qovery_environment` data source reads `isolated` and `isolation_open_ports`, the ports open to sources outside the environment.

`isolated` says what the environment asks for, not what the cluster applies. It stays `true` while the environment runs without isolation when:

- the cluster's `network.isolation.disable_all_policies` is `true`;
- the cluster's kind doesn't support isolation (supported: managed AWS EKS, Azure AKS, GCP GKE and Scaleway Kapsule);
- the environment has apps discovered by ArgoCD;
- the cluster's engine is too old to apply isolation.

## When Qovery refuses a turn-on

Qovery refuses to turn isolation on while the cluster's engine doesn't apply isolation yet, and on an environment with apps discovered by ArgoCD. `terraform apply` then fails with Qovery's message and changes nothing: a new environment isn't created, and an existing one keeps `isolated = false`. Setting `true` again on an environment that is already isolated is accepted.

## When a change takes effect

A change to `isolated` takes effect at the environment's next deploy or restart. A deployment already queued keeps the previous value.

During an apply, the provider redeploys the environment only when its variables or secrets change. A change to `isolated` alone waits for the next deploy or restart of the environment.

## Cluster settings

Four keys of `advanced_settings_json` on `qovery_cluster` control isolation:

| Key | Type | Effect |
|---|---|---|
| `network.isolation.new_environments_isolated` | bool | Whether environments created on the cluster without `isolated` start isolated. Read only when an environment is created: changing it never changes existing environments. |
| `network.isolation.disable_all_policies` | bool | The cluster-wide off switch. When `true`, Qovery removes every isolation NetworkPolicy of the cluster at the next cluster deploy and at each environment's next deploy or restart, whatever the environments' `isolated` says. |
| `network.isolation.allowed_namespaces` | list of strings | Namespaces whose pods may open connections to isolated environments, for example the namespace of a monitoring agent. |
| `network.isolation.allowed_cidrs` | list of strings | IP ranges, in CIDR notation, allowed to open connections to isolated environments. Don't list a range that holds the cluster's nodes, pods or services. |

```terraform
resource "qovery_cluster" "my_cluster" {
  # ...

  advanced_settings_json = jsonencode({
    "network.isolation.new_environments_isolated" = true
    "network.isolation.disable_all_policies"      = false
    "network.isolation.allowed_namespaces"        = ["monitoring"]
    "network.isolation.allowed_cidrs"             = ["192.0.2.0/24", "198.51.100.0/24"]
  })
}
```

- Qovery keeps the order of each list, and so does the state.
- Qovery checks the values when it saves them, and `terraform apply` fails with its message on a value it refuses. The [Qovery API documentation](https://api-doc.qovery.com) lists the rules.
- Removing a key from `advanced_settings_json` keeps its current value, as for every advanced setting: the off switch stays on and the allowed sources stay allowed. Write `false` or `[]` to reset a key.
- On a catalog-managed cluster, only `network.isolation.disable_all_policies` applies. The other three keys show a difference on every plan: leave them out.
- A key Qovery refuses when it creates the cluster fails the apply after the cluster exists in Qovery, and Terraform doesn't track that cluster. Delete that cluster in Qovery, or import it with `terraform import`, before the next apply.
