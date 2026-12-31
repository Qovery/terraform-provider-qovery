---
page_title: "Network isolation - Qovery Provider"
subcategory: ""
description: |-
  How to isolate an environment from the other environments of its cluster, open chosen ports while it is isolated, allow chosen environments and projects to reach it, check that isolation is applied, and the cluster settings that control isolation.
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

The `qovery_environment_network_isolation_status` data source tells whether Qovery applies it: see [Checking that isolation is applied](#checking-that-isolation-is-applied).

## When Qovery refuses a turn-on

Qovery refuses to turn isolation on while the cluster's engine doesn't apply isolation yet, and on an environment with apps discovered by ArgoCD. `terraform apply` then fails with Qovery's message and changes nothing: a new environment isn't created, and an existing one keeps `isolated = false`. Setting `true` again on an environment that is already isolated is accepted.

## When a change takes effect

A change to `isolated` takes effect at the environment's next deploy or restart. A deployment already queued keeps the previous value.

During an apply, the provider redeploys the environment only when its variables or secrets change. A change to `isolated` alone waits for the next deploy or restart of the environment.

## Opening ports while isolated

`qovery_environment_isolation_open_ports` opens chosen ports of the environment's services to callers outside the environment while it is isolated:

```terraform
resource "qovery_environment_isolation_open_ports" "production" {
  environment_id = qovery_environment.production.id

  ports = [
    {
      service_id = qovery_container.api.id
      port       = 8080
      protocol   = "TCP"
    },
  ]
}
```

- Each entry opens one port of one service, the port its pods listen on, to every pod of the cluster and to any address that can reach the pods. The other services of the environment don't get it.
- Qovery uses the list only while the environment is isolated.
- A service's public TCP and UDP ports are already open: list only the ports that must take connections from outside the environment without being public.
- For an agent that runs on the cluster, such as a monitoring or logging agent, add its namespace to the cluster's `network.isolation.allowed_namespaces` instead.
- The resource holds the environment's whole list: declare one per environment. Destroying it clears the list, and a destroy that Qovery refuses fails, so no port stays open behind a removed resource. Only a 404 counts as an environment already gone: a 403, such as a token that lost access to the environment, fails the refresh and the destroy and keeps the resource in the state.
- Qovery checks the entries, such as their number and that each service belongs to the environment, and `terraform apply` fails with its message on a list it refuses.
- When a listed service is deleted outside Terraform, Qovery leaves its entry out, and `terraform apply` fails with a message that names its `service_id`. Remove that entry from `ports`.
- Pointing the resource at an environment created or replaced in the same apply can fail once with Terraform's "Provider produced inconsistent final plan" error. Nothing is written, and the next `terraform apply` replaces the resource.
- A preview environment's list can't be managed, as Qovery refuses every edit of a preview environment: apply and destroy both fail. Drop the resource with `terraform state rm`, which leaves the environment's ports as they are.

A change to the list takes effect at the environment's next deploy or restart, as for `isolated`. Open the ports in an apply before the one that turns isolation on, and list the ports resource in the `depends_on` of the environment's `qovery_deployment`, so the deploy starts once the list is written:

```terraform
resource "qovery_deployment" "production" {
  environment_id = qovery_environment.production.id
  desired_state  = "RUNNING"

  depends_on = [
    qovery_container.api,
    qovery_environment_isolation_open_ports.production,
  ]
}
```

When one apply adds ports, turns isolation on and changes the environment's variables, the redeploy that the variable change starts can run before the ports are written. The environment is then isolated with those ports closed until its next deploy or restart.

## Allowing environments and projects while isolated

`qovery_environment_isolation_allowed_traffic_sources` lists the environments and projects whose pods may open connections to the environment while it is isolated:

```terraform
resource "qovery_environment_isolation_allowed_traffic_sources" "production" {
  environment_id = qovery_environment.production.id

  sources = [
    {
      kind = "ENVIRONMENT"
      id   = qovery_environment.backoffice.id
    },
    {
      kind = "PROJECT"
      id   = qovery_project.data.id
    },
  ]
}
```

- An `ENVIRONMENT` source is one environment of the same organization and the same cluster. A `PROJECT` source stands for the project's environments on this environment's cluster, preview environments excluded.
- Two environments can list each other in the same configuration: the lists depend on the environments, never the other way round.
- The resource holds the environment's whole list, from 0 to 50 entries: declare one per environment, in one Terraform configuration only. `sources = []` keeps the list empty, and destroying the resource clears it.
- Creating the resource on an environment that already holds entries that differ from the configuration fails, and nothing is written: import the list with `terraform import`, using the environment id, then plan again. This keeps the entries set outside Terraform from being dropped unseen.
- Qovery checks only the entries an apply adds: each source must exist, be in the organization, be visible to the token, and, for an environment, be on the same cluster. A refused apply saves nothing, and its error names each refused entry by kind and id, with Qovery's code and message.
- Adding entries opens for every organization at once, with an engine release of Qovery. Until then, an apply that adds an entry fails with `NOT_AVAILABLE_YET` and saves nothing, the removals included. Keeping and removing entries, and `sources = []`, work already.
- An entry the token can't view is read by its kind and id only, and it stays in the list only while it stays in `sources`: keep it there. Like any entry missing from the configuration, it is removed at the next apply, and a token that can't view that source can't add it back. Replacing the resource (`terraform apply -replace`, or a destroy then an apply) clears it too.
- When a source is deleted, Qovery removes its entry from every list. A source referenced through its resource, such as `qovery_environment.backoffice.id`, converges once Terraform recreates it. A source written as a fixed id makes every apply fail, naming it as not found, until the configuration drops it.
- Don't set `create_before_destroy` on the resource: the new list would be written before the old one is cleared, and the destroy would then empty it.
- Only a 404 counts as an environment already gone. A 403, such as a token that lost access to the environment, or a token used from an IP address outside its allowed ranges, fails the refresh and the destroy and keeps the resource in the state.
- Pointing the resource at an environment created or replaced in the same apply can fail once with Terraform's "Provider produced inconsistent final plan" error. Nothing is written, and the next `terraform apply` replaces the resource.
- Qovery uses the list only while the environment is isolated, and the apply warns when it isn't.

A change to the list takes effect at the environment's next successful deploy or restart. Until then, a removed source may still connect, and the apply warns, naming it. List the resource in the `depends_on` of the environment's `qovery_deployment`, so the deploy starts once the list is written. To redeploy on each change of the list, also set the deployment's `version` to a UUID derived from the list with `uuidv5`: every service of the environment then redeploys whenever the list changes.

```terraform
resource "qovery_deployment" "production" {
  environment_id = qovery_environment.production.id
  desired_state  = "RUNNING"
  version        = uuidv5("oid", jsonencode(qovery_environment_isolation_allowed_traffic_sources.production.sources))

  depends_on = [
    qovery_container.api,
    qovery_environment_isolation_allowed_traffic_sources.production,
  ]
}
```

## Checking that isolation is applied

The `qovery_environment_network_isolation_status` data source reads whether Qovery applies an environment's isolation now, and the reason for that state. Read it in a `check` block:

```terraform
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
```

- A state or a reason that Qovery adds after this provider version makes the data source fail to read until you upgrade the provider. That is why the example reads it in a `check` block: there, a failed read and a failed assertion are warnings, and the plan and the apply go on. Outside a `check` block, a failed read fails the plan.
- `depends_on` on the deployment reads the status once the apply has deployed the environment.
- `state` says `APPLIED` only when the environment's last successful deploy or restart applied the current rules. After a change to `isolated`, to the open ports, or to the cluster's `network.isolation.allowed_namespaces` or `network.isolation.allowed_cidrs`, it says `PENDING_REDEPLOY` until the next deploy or restart, except in the cases the table below lists.
- `reason` is null when `state` is `APPLIED`, except on a catalog-managed cluster, where it is `BASE_POLICY_ONLY`: the environment's rules and open ports are applied there, the cluster's allowed namespaces and CIDRs are not.

| `reason` | `state` | Meaning |
|---|---|---|
| `BASE_POLICY_ONLY` | `APPLIED` | Catalog-managed cluster: the environment's rules and open ports are applied, the cluster's `network.isolation.allowed_namespaces` and `network.isolation.allowed_cidrs` are not. |
| `ISOLATION_OFF` | `NOT_APPLIED` | `isolated` is `false` and nothing is left to remove. |
| `KILL_SWITCH_ON` | `NOT_APPLIED`, or `PENDING_REDEPLOY` until the policies are removed | The cluster's `network.isolation.disable_all_policies` is `true`. |
| `CLUSTER_NOT_SUPPORTED` | `NOT_APPLIED` | The cluster's kind doesn't support isolation. |
| `ARGOCD_DISCOVERED` | `NOT_APPLIED` | The environment has apps discovered by ArgoCD, whose workloads can run outside its namespace. |
| `NEVER_DEPLOYED` | `PENDING_REDEPLOY` | No deploy or restart since the environment was created. |
| `SETTINGS_CHANGED` | `PENDING_REDEPLOY` | `isolated`, the open ports, or the cluster's `network.isolation.allowed_namespaces` or `network.isolation.allowed_cidrs` changed since the last deploy or restart. |
| `LAST_DEPLOYMENT_FAILED` | `PENDING_REDEPLOY` | The last deploy or restart failed. |
| `ENGINE_OUTDATED` | `PENDING_REDEPLOY` | The last deploy or restart ran on an engine that doesn't apply isolation: update the engine, then redeploy the environment. |
| `ENGINE_VERSION_UNKNOWN` | `UNKNOWN` | Qovery can't compare the engine version of the last deploy. |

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
- On a managed EKS, AKS, GKE or Kapsule cluster created since the default changed, `network.isolation.new_environments_isolated` can start as `true`, so its new environments start isolated by default: the other environments of the cluster can't open new connections to them, and their public ports and [open ports](#opening-ports-while-isolated) stay reachable. Older clusters keep their value. Write `"network.isolation.new_environments_isolated" = false` in `advanced_settings_json` to turn it off: the environments created afterwards start not isolated, and the existing ones keep their `isolated`.
- `terraform import` of such a cluster records the key, as `true` differs from its default, `false`. When `advanced_settings_json` is set but leaves the key out, the first plan after the import shows it leaving `advanced_settings_json`: applying that plan keeps `true` in Qovery, and the next plans show no difference.
- On a catalog-managed cluster, only `network.isolation.disable_all_policies` applies. The other three keys show a difference on every plan: leave them out.
- A key Qovery refuses when it creates the cluster fails the apply after the cluster exists in Qovery, and Terraform doesn't track that cluster. Delete that cluster in Qovery, or import it with `terraform import`, before the next apply.
