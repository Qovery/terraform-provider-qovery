# Changelog

All notable changes to the Qovery Terraform provider are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Each entry
references the pull request or the `QOV-XXXX` ticket that introduced it. Changes released
before 0.87.0 are not listed here; see the
[GitHub releases](https://github.com/qovery/terraform-provider-qovery/releases) and the
commit history.

Breaking changes are listed first in each release, under **Breaking changes**, and are
explained in the matching upgrade guide.

## [Unreleased]

### Changed

- The `qovery_environment.isolated` description and the Network isolation guide say that a managed
  EKS, AKS, GKE or Kapsule cluster created since the default changed can start
  `network.isolation.new_environments_isolated` as `true`, so its new environments start isolated
  by default. The guide says how to turn it off and that `terraform import` of such a cluster
  shows a one-off difference for the key. (FAC-1191)

## [1.19.0] - 2026-12-30

### Added

- `qovery_environment_isolation_allowed_traffic_sources` lists the environments and projects whose
  pods may open connections to an environment while it is isolated. It holds the environment's
  whole list, refuses to create over a different list set outside it (import it instead), and
  destroying it clears the list. (FAC-1001)

## [1.18.0] - 2026-12-22

### Added

- `qovery_environment.isolated` asks for network isolation: once the cluster applies it, the
  environment takes no new connections from the other environments of its cluster. When omitted,
  Qovery takes the cluster's `network.isolation.new_environments_isolated` at creation, and removing
  it keeps the current value. (FAC-327)
- The `qovery_environment` data source reads `isolated` and `isolation_open_ports`. (FAC-327)
- The four network isolation keys of `qovery_cluster.advanced_settings_json` are documented in the
  new Network isolation guide, with an example. (FAC-327)
- `qovery_environment_isolation_open_ports` opens chosen ports of an environment's services to
  callers outside the environment while it is isolated. It holds the environment's whole list, and
  destroying it clears the list. (FAC-327)
- The `qovery_environment_network_isolation_status` data source reads whether Qovery applies an
  environment's network isolation now, and the reason for that state: `reason` is set whenever
  isolation isn't applied, and also with `APPLIED` on a catalog-managed cluster
  (`BASE_POLICY_ONLY`). (FAC-327)

## [1.17.1] - 2026-12-14

### Fixed

- `qovery_container`: changing a storage size no longer re-creates the disk. The update keeps the
  storage of the same `mount_point`, as `qovery_application` does; changing the `mount_point`
  still replaces the disk. (QOV-2791)

## [1.17.0] - 2026-12-11

### Added

- `qovery_job` can run a job with KEDA through `schedule.keda`: KEDA polls the `scalers` and
  starts one job per pending event, up to `max_replica_count` at the same time. It also sets
  the polling interval, the minimum number of jobs, the history limits, the scaling strategy and
  how several scalers combine. It requires KEDA on the cluster and cannot be combined with
  `cronjob`, `lifecycle_type`, `on_start`, `on_stop` or `on_delete`. The `qovery_job` data
  source reports it. Reading a job run by KEDA no longer fails. (#695)

### Fixed

- The plan no longer rejects a scaler of `autoscaling` whose `config_json` or `config_yaml` is
  built from a resource not created yet: the check that it sets exactly one of them waits for
  the value. (#695)

## [1.16.0] - 2026-12-09

### Added

- `qovery_environment` takes `on_demand_preview`: when `true`, a pull request on a service with
  `auto_preview = true` gets a comment with the commands that start its preview, instead of a
  preview started right away. Removing the attribute keeps the current value. The
  `qovery_environment` data source reports it. (QOV-2790)

### Changed

- Creating or replacing a `qovery_environment` without `on_demand_preview` now gives `false`,
  also under a project deployment rule (which gives `true` from the Console). Existing
  environments keep their value. If you rely on a project deployment rule to turn it on, declare
  `on_demand_preview = true` on those environments after upgrading, before any create or
  replace. (QOV-2790)

## [1.15.0] - 2026-12-08

### Added

- `ports` of `qovery_application` and `qovery_container` take `public_path` and
  `public_path_rewrite`, and their data sources report them, so services can share a custom
  domain by serving different paths on `HTTP` ports. An omitted value keeps the one stored on
  an existing port, and a new public `HTTP` or `GRPC` port gets the path `/`; set
  `public_path = "/"` to reset the path and `public_path_rewrite = ""` to remove the rewrite.
  Plan rejects a path on a port that is not a public `HTTP` or `GRPC` port, a value without a
  leading `/`, a rewrite without a path, and different rewrites on one service. Paths on
  `qovery_helm` ports are not supported yet. (QOV-2571)

### Fixed

- Applying `qovery_application` or `qovery_container` no longer resets to `/` a port path set
  in the Qovery Console or the API. (QOV-2571)

## [1.14.0] - 2026-12-08

### Added

- `qovery_cluster` takes `features.karpenter.qovery_node_pools.gpu_override.capacity_reservation_ids`,
  a set of up to 30 EC2 On-Demand Capacity Reservation IDs the GPU nodes launch into, on AWS EKS
  clusters with `spot_enabled = false`. Removing the attribute, or setting it to `[]`, clears the
  reservations. The `qovery_cluster` data source reports it. A declared `gpu_override` without
  `capacity_reservation_ids` clears reservations set outside Terraform on the next apply, and the
  plan shows their removal: if you set them from the Qovery Console or API, declare them before
  upgrading. (QOV-2702)

## [1.13.1] - 2026-12-07

### Changed

- Applications, containers and jobs are now deployed, stopped and read for status through the
  kind-free `/service/{id}` routes, instead of the per-kind routes the Qovery API marks
  deprecated. Existing configurations plan no change, and the state stays the same.
  (QOV-2675, #688)

## [1.13.0] - 2026-12-07

### Added

- `qovery_organization_member` takes `role_ids`, a set of 1 to 10 roles, so a member can hold
  several roles. Set exactly one of `role_id` and `role_ids`: the plan rejects both and neither.
  A pending invitation carries a single role, so the plan rejects several roles in `role_ids`
  until the invitation is accepted. The `qovery_organization_member` data source reports
  `role_ids`. (QOV-2659, #687)

### Changed

- `qovery_organization_member.role_id` is now optional, as `role_ids` can replace it. Existing
  configurations plan no change. With `role_id`, roles added to the member outside Terraform
  are not reported: use `role_ids` to track them. (QOV-2659, #687)

## [1.12.0] - 2026-12-02

### Added

- `qovery_application` can run a prebuilt image from a container registry: set `source.image`
  (`registry_id`, `image_name`, `tag`) instead of `git_repository`. Changing from one to the
  other updates the application in place, keeping its id, domains and variables, and the next
  deployment uses the new source. Qovery turns `auto_preview` off on such a switch: the provider
  sets it back with a second update, so previews stay off until that update lands. The plan
  rejects `build_mode`, `dockerfile_path`, `docker_target_build_stage`, `build_settings`,
  `deployment_restrictions` and `auto_deploy = true` next to `source.image`, and `auto_deploy`
  defaults to `false` there: nothing redeploys an image application on a new tag.
  Configurations and state written by earlier releases plan no change. The
  `qovery_application` data source reports `source`. (QOV-2738, #684)

## [1.11.0] - 2026-11-25

### Added

- `qovery_container` and its data source get `deployment_restrictions`: on a container with
  `source.git_repository`, a push deploys the container only if the files it changes pass the
  rules. The plan rejects rules on a container that runs a registry image: remove the block when
  switching to one, which deletes the rules in Qovery. When you upgrade, the next apply on a
  container with no `deployment_restrictions` block deletes the rules Qovery already holds for it,
  both rules set in the Qovery Console on a Git container and rules left from before a switch to an
  image: to keep rules managed in the Console, set
  `lifecycle { ignore_changes = [deployment_restrictions] }`. (QOV-2669, #681)

### Changed

- `auto_deploy` and `auto_preview` can now be `true` on a `qovery_container` with
  `source.git_repository`: a push to the branch deploys the container, and a pull request adds it
  to its preview environment. The plan used to reject both. Left out, they still default to
  `false` on such a container, and the plan shows the difference when Qovery holds `true`.
  Anyone who can push to the branch can deploy the container, and a preview builds the pull
  request's code, pull requests from forks included, and runs it with the environment's variables
  and secrets. (QOV-2669, #678)
- The `deployment_restrictions` of `qovery_application`, `qovery_job` and `qovery_helm` are now
  read and written through the Qovery API shared by every service kind,
  `/service/{serviceId}/deploymentRestriction`. The rules, the plan and the restriction error
  messages stay the same. (QOV-2669, #679)

### Fixed

- When Qovery refuses an `external_secrets` or `external_secret_files` entry because its key
  already exists (409), the error now reads `409 Conflict - <reason>`. It used to hold Go pointers
  such as `%!s(*string=0x…)`. Other API errors keep their message. (QOV-2669, #679)
- Leaving out (or removing) `deployment_restrictions` from a `qovery_application`, `qovery_job` or
  `qovery_helm` now deletes the rules Qovery holds for it, rules set in the Qovery Console
  included. The apply used to fail with "Provider produced inconsistent result after apply". To
  keep rules managed in the Console, set `lifecycle { ignore_changes = [deployment_restrictions] }`.
  (QOV-2669, #680)

## [1.10.0] - 2026-11-20

### Changed

- Creating a `qovery_container` with `source.git_repository` is now allowed, in one apply, and so
  is recreating one after a change of `environment_id`. The plan used to reject it and ask to
  create the container with an image first. Until the first build, `registry_id`, `image_name`
  and `tag` report the registry of the cluster, the repository name and the tag
  `pending-first-build`. (QOV-2587, #676)

## [1.9.0] - 2026-11-19

### Added

- `source.git_repository` and `build_settings` on `qovery_container`: an existing container
  switches in place from a registry image to an image Qovery builds from a Dockerfile in a Git
  repository, and back, keeping its id, volumes and built-in variables. Qovery cannot create a
  container from a Git repository: create it with an image first. The `qovery_container` data
  source reports `source` and `build_settings`. (QOV-2568, #674)

### Changed

- `registry_id`, `image_name` and `tag` of `qovery_container` are now optional and computed. Set
  them for a container that runs a registry image, as before; on a container with
  `source.git_repository` they report the image Qovery last built, so a new build plans no change.
  `auto_deploy` still defaults to `true` on an image container; on a Git container it defaults to
  `false` and cannot be `true`, and `auto_preview` cannot be `true`. (QOV-2568, #674)

## [1.8.0] - 2026-11-19

### Changed

- Adding a KEDA `autoscaling` block to an application or container that scales with the native
  HPA (`min_running_instances` lower than `max_running_instances`) now works in one apply. The
  plan used to reject the switch and ask for two applies; Qovery now removes the HPA before it
  creates the KEDA ScaledObject. (QOV-2564, #668)

## [1.7.1] - 2026-11-13

### Added

- `autoscaling.initial_cooldown_period_seconds`, `autoscaling.idle_replica_count` and
  `autoscaling.advanced_yaml` on applications and containers, and on their data sources, set the
  KEDA ScaledObject `initialCooldownPeriod`, `idleReplicaCount` and `advanced` fields. Use
  `advanced_yaml` with `horizontalPodAutoscalerConfig.behavior` to tune how fast a service scales
  up and down. (QOV-2465, #667)

## [1.7.0] - 2026-11-12

### Changed

- `autoscaling.scalers` on applications and containers, and on their data sources, is now a list
  instead of a set, and each scaler has a read-only `id`. The HCL stays the same and the state is
  upgraded automatically. The list keeps the order of the config; the first plan after the upgrade
  can show the scalers reordered to follow it, once, without recreating them. (#666)

### Fixed

- Applying an application or container with an `autoscaling` block no longer recreates its KEDA
  scalers. Each recreated scaler got a new KEDA TriggerAuthentication, and the next deployment ran
  it without credentials until the following one. The provider now sends each scaler's `id` so
  Qovery updates it in place. A scaler keeps its id when the config reorders, adds, removes or
  edits scalers: it is matched to the state scaler with the same attributes, then the same
  `scaler_type` and `role`. (#666)

## [1.6.2] - 2026-11-06

### Fixed

- An application or container whose `autoscaling` scaler sets an inline `trigger_authentication`
  now applies. It used to fail with "Provider produced inconsistent result after apply", and every
  later plan wanted to replace the scalers: Qovery ignores the `name` sent and generates one. The
  state now keeps the configured `name`; after an import it holds the generated one until the next
  apply. (#661)

## [1.6.1] - 2026-11-06

### Fixed

- Raising `cpu` or `memory` on an application, container or job together with
  `resources.override.limit.cpu_in_milli` or `resources.override.limit.ram_in_mib` in
  `advanced_settings_json` now passes in one apply. It used to fail with "Ram limit (…) must be
  greater than ram request (…)" and needed a first apply for the limit and a second for the request.
  (#660)

## [1.6.0] - 2026-11-04

### Added

- `healthchecks.startup_probe` on applications, containers and jobs: an optional Kubernetes
  startup probe, with the same attributes as the readiness and liveness probes. The readiness and
  liveness probes wait until it passes, so a slow start no longer needs a long liveness delay. The
  matching data sources report it. Removing it from the config removes the probe. Until now, every
  apply cleared a startup probe set from the Console or the API; it now shows in the plan instead.
  (QOV-733)

## [1.5.0] - 2026-11-03

### Added

- `external_secrets.json_target_key`: select a nested JSON property or array element from an
  external secret on applications, containers, jobs, Helm services, Terraform services and
  environments. The matching data sources report the selector. Removing it restores whole-secret
  resolution. (QOV-2351)

### Fixed

- `qovery_blueprint`: when `icon_uri` is omitted, a new blueprint now takes the icon of its
  catalog entry, as in the Console, instead of `app://qovery-console/terraform`. That icon remains
  the fallback for a catalog entry without one. Existing blueprints keep the icon recorded in the
  state, so upgrading plans no change; to show the catalog icon on one, change its icon from the
  Console. (QOV-2485)

## [1.4.0] - 2026-10-28

### Added

- `qovery_cluster`: `using_wide_credentials`, which runs an AWS EKS cluster with restricted
  permissions. The block takes the wide-scope AWS credentials (`wide_scope_cloud_account_id`),
  which the deployments that need wider permissions use, and an optional, sensitive
  `slack_webhook_url`. It also reports `require_wide_access_to_deploy`, which Qovery sets. Adding
  or removing the block redeploys the cluster. The `qovery_cluster` data source reports it too.
  (QOV-2249)

## [1.3.1] - 2026-10-28

### Fixed

- `qovery_environment`: an apply no longer deletes the aliases Qovery creates for the outputs of
  jobs, Terraform services and blueprints, which the next deploy then recreated. The provider now
  leaves these aliases, in `environment_variable_aliases` and `secret_aliases`, out of the state
  unless the configuration declares them. It reads them from the `is_created_by_qovery` field of
  the Qovery API. (QOV-2464)

## [1.3.0] - 2026-10-26

### Added

- `qovery_container_registry` and `qovery_helm_repository`: `config.password_wo` and
  `config.password_wo_version`, a write-only form of `config.password`. Terraform 1.11 and
  later send it to Qovery without storing it in the plan or the state. Changing the value alone
  does not trigger an update, so change `config.password_wo_version` to send a new value.
  `config.password` works as before, and switching to `config.password_wo` is an in-place
  update. The new
  [Keeping secrets out of the state](https://registry.terraform.io/providers/qovery/qovery/latest/docs/guides/keeping-secrets-out-of-the-state)
  guide lists the ways to keep secret values out of the state file. (QOV-2455)
- `qovery_application`, `qovery_container`, `qovery_job`, `qovery_helm`, `qovery_environment`
  and `qovery_project`: `secrets[].value_wo` and `secrets[].value_wo_version`, a write-only
  form of `secrets[].value`. `value` becomes optional, and each entry sets `value` or
  `value_wo`. Changing the value alone does not trigger an update, so change `value_wo_version`
  or the `description` of the entry to send a new value. Switching an entry to `value_wo`
  updates the secret in place and keeps its ID. `secret_aliases`, `secret_overrides` and
  `secret_files` have no write-only form. (QOV-2455)

### Changed

- `qovery_application`, `qovery_container`, `qovery_job`, `qovery_helm`, `qovery_environment`
  and `qovery_project`, resources and data sources: `secrets` is an ordered list instead of a
  set, as Terraform does not allow a write-only attribute in a set. The configuration syntax is
  the same and existing states read as they are. Entries are matched by key, so a
  configuration that lists them in another order than the state plans one update. That update
  sends no secret request, but it still calls the update of the resource with unchanged
  settings, and the state then follows the configuration order. Two entries with the same key
  fail. (QOV-2455)
- Go toolchain upgraded to 1.27.3, golangci-lint to v2.15.0 and mockery to v2.53.8. (QOV-2457)

## [1.2.2] - 2026-10-23

### Changed

- `qovery_application`, `qovery_job` and `qovery_terraform_service`: when the `build_settings`
  block is not set, `terraform plan` warns about each deprecated `build.*` key that
  `advanced_settings_json` sets, and names the `build_settings` attribute to use instead.
  Setting such a key next to the block still fails, as before. Only keys written in the
  configuration warn, not those read back from the API. A future major release will reject
  them. (QOV-2233)

## [1.2.1] - 2026-10-22

### Added

- `qovery_custom_role`: `project_permissions[].permissions[]` accepts `shell` and `port_forward`,
  the permissions to open a shell (`qovery shell`, Cloud Shell) and to port-forward on the services
  of that environment type. Neither can be `true` with `NO_ACCESS`. When not set, they follow
  the level on each apply: on from `DEPLOYER` up, off below. The `qovery_custom_role` data source
  reports them.

### Fixed

- `qovery_application`, `qovery_job` and `qovery_terraform_service`: updating the advanced
  settings no longer sends the deprecated `build.*` keys unless `advanced_settings_json` sets
  them. The provider used to copy them from the current settings into every update. The API
  keeps the stored build settings when the keys are omitted, so plans and build settings are
  unchanged. (QOV-2233)

## [1.2.0] - 2026-10-22

### Added

- `terraform plan` now rejects a malformed reference to a Qovery entity, which before failed
  only at `apply`. The attributes that hold the id of a Qovery organization, cluster, project,
  environment, deployment stage, credentials, registry, helm repository, git token, blueprint,
  role, secret manager access, or labels and annotations group must be UUIDs in lowercase with
  dashes, as the API returns them: for example `cluster_id`, `environment_id`,
  `labels_group_ids`, and the `is_after` / `is_before` of a `qovery_deployment_stage`. Ids of
  other systems, such as AWS subnets or GCP projects, are not checked. (QOV-2305)
- `qovery_container_registry` and `qovery_helm_repository`: `terraform plan` now checks that
  `config` sets the credentials the `kind` requires, which before failed only at `apply`:
  `region` and either `role_arn` or both `access_key_id` and `secret_access_key` for `ECR` and
  `OCI_ECR`; `region`, `scaleway_access_key`, `scaleway_secret_key` and `scaleway_project_id`
  for `SCALEWAY_CR` and `OCI_SCALEWAY_CR`; `region` and either `json_credentials` or the
  Workload Identity Federation keys for `GCP_ARTIFACT_REGISTRY`; a `username` whenever a
  `password` is set for `GITHUB_CR`; and `username` and `password` together for the `HTTPS` and
  `OCI_*` helm repository kinds that take them, `OCI_GITHUB_CR` included. A kind that allows
  anonymous access still needs no `config`. (QOV-2305)
- `qovery_container_registry` with the `ECR` kind and `qovery_helm_repository` with the
  `OCI_ECR` kind: `config` accepts `role_arn`, an AWS IAM role Qovery assumes instead of using
  static keys. A registry that uses a role can now be created from Terraform, and one created in
  the Console can be imported and updated. Before, an update sent the config without the role
  and the API rejected it. The configuration of such a registry that sets only `region` must now
  add its `role_arn`. Setting `role_arn` with `access_key_id` or `secret_access_key` fails at
  `terraform plan`, since the API keeps only one of them. (QOV-2383)

## [1.1.0] - 2026-10-20

### Added

- `qovery_cluster`: with the `AWS_ROLE_ARN` type, `secret_manager_accesses[].authentication`
  accepts `assume_role_arn` and `assume_role_external_id`. The External Secrets Operator then
  assumes that role after authenticating with `role_arn`, for example to read secrets stored in
  another AWS account. Setting them with any other type is an error. The `qovery_cluster` data
  source reports them.
- `qovery_organization`: `plan` accepts `STARTER_2026`, `GROWTH_2026` and `SCALE_2026`, the plans
  added to the Qovery API.

### Fixed

- `qovery_application`, `qovery_job` and `qovery_terraform_service`: advanced settings are compared
  with the defaults of the service's cluster, which can differ from the generic defaults (for
  example build resources). A value equal to its cluster's default no longer shows as an override
  in plans or on import. Resources imported earlier may keep such a value in their configuration;
  removing it is safe (QOV-2424).

## [1.0.3] - 2026-10-12

### Added

- `qovery_application`, `qovery_job` and `qovery_helm`: the git repository takes an optional
  `provider` (`GITHUB`, `GITLAB` or `BITBUCKET`), so a service can build from a self-hosted
  instance such as GitLab self-managed or GitHub Enterprise. Before, the provider was detected
  from the URL only, and any host other than `github.com`, `gitlab.com` or `bitbucket.org` failed
  with `unable to detect git provider from URL`. Omitting `provider` keeps the detection, which
  now reads the host of the URL as the API does, and a `provider` that conflicts with a `github.com`,
  `gitlab.com` or `bitbucket.org` host is rejected before the API call.
  The data sources report the provider. (QOV-2384)

### Fixed

- Qovery API calls are now retried with backoff when a failure is transient and a retry is
  safe. Reads and deletes are retried on a `429 Too Many Requests`, a 5xx, or a network error.
  A create, an update or a deploy is retried only on a `429` or when the connection could not
  be opened, so an action the API may already have performed is never sent twice. A
  `Retry-After` header is honoured. Before, only a few cluster and database reads were retried,
  and any other call failed the `terraform plan` or `apply` on the first transient error.
  (QOV-2304)
- `qovery_cluster`: when reading the cluster status failed after a stop, the error was
  swallowed and the cluster `state` was saved as null. The apply now returns the error.
  (QOV-2304)

## [1.0.2] - 2026-10-06

### Fixed

- `qovery_cluster`: a transient 5xx from the API while reading a cluster is now retried with
  backoff, instead of failing the `terraform plan` or `apply` with `Could not read cluster ...
  500 Internal Server Error`. (QOV-2356)
- `qovery_database`: the documentation recommended `mode = "MANAGED"` for a managed database
  such as Amazon RDS. It now recommends a `qovery_blueprint`, as the Qovery Console does;
  `mode = "MANAGED"` keeps working. (QOV-2319)

## [1.0.1] - 2026-10-01

### Fixed

- `qovery_cluster`: creating a `SELF_MANAGED` cluster works again. Since 1.0.0 the create
  deployed the new cluster, which the API refuses with `You cannot deploy a self-managed
  cluster`, and the cluster was created in Qovery but missing from the Terraform state. A
  create no longer forces a deploy: a new managed cluster is still deployed. (QOV-2355)

## [1.0.0] - 2026-10-01

1.0.0 is the first stable release of the provider. Read the
[1.0 upgrade guide](docs/guides/upgrade-to-1.0.md) before upgrading from a 0.x release.

### Breaking changes

- **`qovery_cluster`**: the global `features.karpenter.spot_enabled` is removed from the
  resource and the data source. A Karpenter node pool without `spot_enabled` now runs on
  on-demand instances: the per-node-pool `spot_enabled` defaults to `false`, and the provider
  sends an explicit value for every node pool instead of letting the API apply the global
  flag. A node pool that runs on spot instances without being declared shows up in
  `terraform plan`, with a warning, instead of being moved by the next apply without notice.
  The data source always reports the stable and default node pools. Pin your node pools on 1.0,
  before the first apply, as described in the upgrade guide. (QOV-2301)
- **`qovery_cluster`**: `routing_table` and `labels_group_ids` are managed as a whole. The
  refresh always reads the API, so a route or labels group added, changed or removed from the
  Console shows up in `terraform plan` even when the attribute is omitted, and the next apply
  reverts it. Omitting the attribute now means no route and no labels group: removing it from
  the configuration deletes the routes or detaches the labels groups, and `routing_table = []`
  deletes the remaining routes. Import and the data source report the routes and labels groups
  attached to the cluster. Add the routes and labels groups you manage from the Console to
  the configuration before upgrading. (QOV-2029)
- **`qovery_cluster`**: omitted `instance_type`, `disk_size`, `min_running_nodes` and
  `max_running_nodes` plan the Qovery default instead of keeping the last value, on the
  clusters whose node group Qovery sizes: `MANAGED` clusters on AWS without Karpenter
  (`t3.xlarge`), Scaleway (`DEV1-L`) and Azure (`Standard_DS2_v2`), with a 40 GB disk and 3 to
  10 nodes. The refresh reads the API, so a value changed from the Console shows up in
  `terraform plan` and the next apply reverts it, and removing one of these attributes plans
  the reset. Karpenter, GCP, self-managed and partially managed clusters ignore the four
  attributes: they keep the value the API reports, and the plan warns when the configuration
  sets one. Declare the node sizing you set from the Console before upgrading, and always
  declare `instance_type` when the cluster's instance type has another CPU architecture than
  the default. (QOV-2328)
- **`qovery_cluster`**: omitting `features` or `keda` plans their defaults instead of keeping
  the last value: the default VPC subnet, no static IP, no existing VPC, no Karpenter, no GKE
  KMS key, and KEDA disabled. A feature or KEDA changed from the Console shows up in
  `terraform plan`, and removing a block, or one of its attributes, plans the reset. A plan that
  removes `features.karpenter`, or turns `features.static_ip` from `true` to `false` on a
  deployed AWS, GCP or Azure cluster, now fails at plan time: the API rejects both, so 0.x
  failed at apply. Declare the features and KEDA you set from the Console before upgrading.
  (QOV-2328)
- **`qovery_cluster`**: `features.gke_kms_key` is Optional only, and setting, changing or
  removing it after creation is a plan error instead of a cluster replacement: the API only
  takes the key when it creates the cluster. (QOV-2328)
- **`qovery_cluster` data source**: `instance_type`, `disk_size`, `min_running_nodes` and
  `max_running_nodes` are read-only and report the API values, including the `KARPENTER` and
  `AUTO_PILOT` instance types and the placeholder node counts of Karpenter, GCP and
  self-managed clusters; remove them from data source configurations. (QOV-2328)
- **`qovery_application`, `qovery_container`, `qovery_job`, `qovery_database`**:
  `labels_group_ids` and `annotations_group_ids` are managed as a whole. The refresh always
  reads the API, so a group attached or detached from the Console shows up in `terraform plan`
  even when the attribute is omitted, and the next apply reverts it. 0.x ignored such a group
  and detached it on the next update without showing it in the plan. Omitting the attribute
  means no group: removing it from the configuration plans the detach. Import records the
  attached groups. In the four data sources both attributes are now read-only and report the
  groups attached to the service; remove them from data source configurations. Add the groups
  you attach from the Console to the configuration before upgrading. (QOV-2326)
- **`qovery_application`, `qovery_container`, `qovery_job`, `qovery_helm`,
  `qovery_environment`, `qovery_project`**: the `description` of environment variables,
  aliases, overrides, files, secrets and secret files is read from the API. A description set
  from the Console now shows up in `terraform plan`, and the next apply clears it when the
  configuration omits it. 0.x kept any description the state did not hold out of the state.
  Import and the data sources report the descriptions. Secret values, and the mount path of
  secret files where the API does not return it, are still taken from the state. Add the
  descriptions you set from the Console to the configuration before upgrading. (QOV-2326)
- **`qovery_application`, `qovery_container`, `qovery_job`, `qovery_helm`, `qovery_database`**:
  omitted service attributes plan the Qovery default instead of keeping the last value:
  `icon_uri` (the icon of the service type), `auto_deploy` (`true`; `false` on `qovery_helm`,
  the value 0.x sent), `auto_preview` (`false`), `ephemeral_storage` (`0`, none),
  `ports.name` (`p<internal_port>`), `ports.protocol` (`HTTP`), the `custom_domains` flags
  `generate_certificate` and `use_cdn` (`false`), and on `qovery_job`
  `schedule.lifecycle_type` (`GENERIC` for a lifecycle job) and
  `source.docker.git_repository.root_path` (`/`, and `""` is now rejected). The refresh reads
  the API, so a value changed from the Console shows up in `terraform plan` and the next apply
  reverts it, and removing one of these attributes from the configuration plans the reset. 0.x
  kept such values out of the plan. Declare the values you set from the Console before
  upgrading. (QOV-2327)
- **`qovery_application`, `qovery_container`, `qovery_job`, `qovery_helm`**: `arguments` on
  applications and containers, the four `schedule` entrypoints of `qovery_job` and both
  `git_token_id` of `qovery_helm` are Optional only: omitting one means none, so an argument
  list, entrypoint or git token set from the Console now shows up in `terraform plan` as a
  removal. The state upgrade turns the empty `arguments` list 0.x stored into null, so an
  unchanged configuration plans nothing. (QOV-2327)
- **`qovery_terraform_service`**: the refresh reads the value of non-secret `variables` from
  the API, so a value changed from the Console shows up in `terraform plan`. 0.x kept the
  state value. Secret values are still taken from the state, because the API does not return
  them. (QOV-2327)
- **`qovery_database`**: a `MANAGED` database without `instance_type` now fails at plan time
  instead of at apply, and a `CONTAINER` database that sets it gets a warning, because the API
  ignores it there. (QOV-2327)
- **`qovery_helm`, `qovery_terraform_service`, `qovery_job`**: changing `blueprint_id`, or the
  `schedule.lifecycle_type` of a job, after creation is a plan error. The API records a
  blueprint only on create and rejects a lifecycle type change, so 0.x planned the change and
  then failed at apply. A job created with a lifecycle type other than `GENERIC` must declare
  it, otherwise the plan fails on the reset to the default. (QOV-2327)
- **`qovery_job`**: `external_host` and `internal_host` are removed from the resource and the
  data source. Both were always null, because the Qovery API reports no host for a job. Remove
  any reference to them from the configuration; the state upgrade drops them, so an unchanged
  configuration plans nothing. (QOV-2342)
- **`qovery_blueprint`**: the refresh reads the API instead of keeping state values. It reports
  every variable whose value differs from its catalog default, so a variable set from the
  Console that the configuration omits shows up in `terraform plan` as a removal, and the next
  apply resets it to the default. 0.x only tracked the declared variables and never reset
  the others. `blueprint` is derived from the deployed tag, so a major version changed from the
  Console shows up as well. A deploy that failed outside Terraform no longer hides the settings
  it saved: only a failed Terraform apply keeps the last applied values, so that the next apply
  retries it. Declare the variables you set from the Console before upgrading. (QOV-2337)
- **`qovery_blueprint`**: changing `icon_uri` after creation is a plan error. The Qovery API
  applies the icon only when the blueprint is created, so 0.x reported the new icon while
  the service kept the old one. The refresh now reads the icon from the service the blueprint
  materialized, so an icon changed from the Console fails the plan until the configuration
  sets the same value. To change the icon, change it from the Console, then set the same value
  in the configuration. (QOV-2337)
- **`qovery_container_registry`, `qovery_helm_repository`, `qovery_custom_role`,
  `qovery_project`**: `description` defaults to `""`, the value the API stores when a request
  omits it. Removing the description from the configuration clears it, and a description set
  from the Console shows up in `terraform plan`. 0.x kept the last value. (QOV-2333)
- **`qovery_organization`, `qovery_git_token`**: `description` is optional only and omitting it
  means no description. Removing it from the configuration clears it, and a description set from
  the Console shows up in `terraform plan` as a removal. `qovery_git_token.bitbucket_workspace` is
  optional only too, and a `BITBUCKET` token without a workspace now fails at plan time instead of
  at apply. The state upgrade turns the empty description 0.x could store into null, so an
  unchanged configuration plans nothing. (QOV-2333)
- **`qovery_custom_role`**: the refresh records every permission that differs from the defaults
  (`VIEWER` on a cluster, `NO_ACCESS` on a project) on a cluster or project the configuration does
  not list. A permission granted from the Console now shows up in `terraform plan` as an entry to
  remove; 0.x reset it on the next apply without showing it. (QOV-2333)
- **`qovery_container_registry`, `qovery_helm_repository`**: the refresh reads the non-secret
  keys of `config` from the API: `region`, `access_key_id`, `username`, `scaleway_access_key`,
  `scaleway_project_id` and the GCP Workload Identity Federation keys, for the kinds that store
  them. A key changed from the Console shows up in `terraform plan`, and import records them.
  0.x kept the whole block from the state. Secrets are still taken from the state, because the
  API never returns them. (QOV-2333)
- **`qovery_aws_credentials`, `qovery_scaleway_credentials`, `qovery_gcp_credentials`,
  `qovery_eks_anywhere_vsphere_credentials`**: the refresh reads the identifiers from the API:
  `access_key_id`, `role_arn`, the Scaleway access key, project and organization, the GCP
  `service_account_email` and `workload_identity_provider_resource`, and `vsphere_user`. An
  identifier changed from the Console shows up in `terraform plan`, and import records them. 0.x
  kept them from the state. Secrets are still taken from the state. (QOV-2333)

### Added

- `qovery_cluster`: `features.karpenter.qovery_node_pools.gpu_override` manages the Karpenter
  GPU node pool, and the data source reports it. Declaring the block creates the pool and
  removing it deletes the pool; the plan warns when it removes the block. (QOV-2318)
- `qovery_cluster`: `consolidate_after` on every Karpenter node pool override, `consolidation`
  and `limits` on `cronjob_override`, and `disk_iops` and `disk_throughput` on
  `features.karpenter`. The data source reports them. Write `consolidate_after` in the largest
  whole unit, the form Qovery returns: `1h`, not `60m`. (QOV-2322)
- `qovery_blueprint` supports `terraform import` by blueprint ID. The data source reports
  `icon_uri`. (QOV-2337)
- The `qovery_cluster` data source reads `kubeconfig` for every cluster the API has one for,
  not only for `PARTIALLY_MANAGED` clusters. (QOV-2328)
- A "Managing changes" guide explains how the provider plans changes and lists the attributes
  that keep their value when removed. (QOV-2319)

### Changed

- `advanced_settings_json` on `qovery_cluster`, `qovery_application`, `qovery_container`,
  `qovery_job`, `qovery_helm` and `qovery_terraform_service` now reflects a Console-side
  change to a tracked key, including a reset to its default value, on refresh and plans it
  back to the configured value. The refresh semantics are documented in the "Managing
  changes" guide. (QOV-2028)
- The Registry documentation is rewritten for 1.0: shorter attribute descriptions shared by
  each resource and its data source, and minimal examples. (QOV-2319)
- `qovery_cluster`: the database and cache subnet lists of `features.existing_vpc` are
  Optional only, so omitting one means none. The state upgrade turns the empty lists 0.x
  stored into null, so an unchanged configuration plans nothing.
  `existing_vpc.eks_create_nodes_in_private_subnet` and `gcp_existing_vpc.private_nodes`
  default to `false`, the value the API stores when they are omitted. (QOV-2328)

### Fixed

- `qovery_cluster`: a configuration that sets `spot_enabled` on only some Karpenter node pools
  no longer moves the other node pools to spot instances on the next unrelated apply. A spot
  change made from the Console on a declared node pool now shows in `terraform plan`.
  (QOV-2301)
- `qovery_cluster`: a dedicated cronjob node pool enabled or disabled from the Console now shows
  in `terraform plan`. The refresh used to ignore it, so the next apply reverted the change
  without the plan showing it. (QOV-2301)
- `qovery_cluster`: an apply no longer deletes a GPU node pool created from the Console while
  the plan shows nothing. The pool now shows in `terraform plan` as `gpu_override` being
  removed; declare the block to keep it. (QOV-2318)
- `qovery_cluster`: an apply no longer clears the Karpenter `consolidate_after`, the cronjob
  node pool consolidation and limits, or the Karpenter node disk IOPS and throughput set from
  the Console while the plan shows nothing. They now show in `terraform plan`; declare them to
  keep them. (QOV-2322)
- `qovery_application`: changing or removing the `description` of a secret, secret alias or
  secret override now reaches the API. The update skipped a change that touched only the
  description and otherwise resent the previous description, so the apply failed with an
  inconsistent result. (QOV-2326)
- `qovery_helm`: a port declared without `protocol` no longer fails the apply; it defaults
  to `HTTP`. `values_override.set = {}` with `set_string` unset no longer fails with an
  inconsistent result. (QOV-2327)
- `qovery_application`, `qovery_helm`: an unrelated change no longer resets
  `git_repository.branch` to the repository's default branch when the configuration omits
  it; the current branch is kept, as documented in the upgrade guide. (QOV-2327)
- `qovery_database`: an update no longer clears the description set from the Console. The
  resource does not manage the description, so the update now resends the current one.
  (QOV-2331)
- `qovery_organization`: an update no longer clears the organization's logo, website and
  icon URLs, and no longer fails with `Organization contact emails cannot be empty` when the
  organization has admin emails. The update resends the current values of the fields the
  provider does not manage. (QOV-2329)
- `qovery_job`: an update of a cron job no longer resets the timezone set from the Console to
  `Etc/UTC`. The provider does not manage the timezone and now sends back the one the job runs
  at. (QOV-2330)
- `qovery_cluster`: updating a cluster with KEDA enabled no longer resets the KEDA availability
  and resource profiles set from the Console to `NORMAL`. Terraform does not manage the
  profiles; the update now resends their current values. (QOV-2332)
- `qovery_terraform_service` data source: a read no longer fails with `Struct defines fields
  not found in object`, which every read hit since 0.60.0. The data source now reports
  `terraform_action` and `backend.blueprint`, and the `value` of a secret variable is `null`
  instead of the `SECRET_VALUE_UNCHANGED` placeholder the API returns in place of secret
  values. (QOV-2334)
- `qovery_deployment` data source: a read no longer fails with `invalid deployment desired
  state`. Qovery stores no deployment object, so the data source reads nothing and echoes its
  arguments; `environment_id` and `desired_state` are always `null`. (QOV-2334)
- `qovery_cluster`: a Scaleway, Azure or self-managed cluster whose configuration declares
  `features` can be created. The provider sent the VPC subnet feature, which the API only
  accepts when it creates an AWS `MANAGED` cluster, so the create failed with a 400 on the
  custom subnet feature. (QOV-2328)
- `qovery_cluster`: `features.gcp_existing_vpc.additional_ip_range_pods_names = []` no longer
  fails the apply with an inconsistent result. (QOV-2328)
- `qovery_helm_repository`: an `OCI_SCALEWAY_CR` repository now sends
  `config.scaleway_project_id`, which the API requires. The provider left it out, so creating
  such a repository failed with a 400. (QOV-2333)
- `qovery_cluster_dns_provider`: `terraform validate` and `terraform plan` accept a
  `cloudflare.api_token` or a `route53.credentials.aws_secret_access_key` that comes from a
  variable or another resource. The provider treated a value not yet known as missing, and
  failed with "must be set". (QOV-2319)
- `qovery_database`: changing `type` or `mode` of an existing database now fails at plan
  time. The API cannot change them, so the update left them unchanged and the same change
  showed in every later plan. To use another type or mode, recreate the database. (QOV-2343)
- `qovery_terraform_service`: a `timeout_seconds` below 60 now fails at plan time. The
  provider accepted it and the API rejected it at apply time with a 400. (QOV-2345)
- `qovery_scaleway_credentials`: the error for a malformed import identifier now gives the
  format `organization_id,scaleway_credentials_id`, the order the import reads. It gave the two
  parts in the reverse order. (QOV-2344)
- Validation errors for a minimum value now say `must be at least <minimum>`. They said
  `must be greater than <minimum>`, although the minimum itself is accepted, for example
  `timeout_seconds = 60` on `qovery_terraform_service`. (QOV-2348)
- `qovery_helm`: the first plan after `terraform import` no longer changes
  `values_override.set`, `set_string` and `set_json` from `{}` to `null` when the
  configuration omits them. An import now reads an empty map as `null`, so a configuration
  that declares `{}` shows that change once instead; applying it changes nothing. (QOV-2354)
- `qovery_cluster`: saving the Karpenter instances from the Console no longer shows in
  `terraform plan`. The Console rewrites the requirements of the node pools and of
  `gpu_override` in its own order, without duplicate values, which the plan showed as a
  difference that changed nothing. A value added or removed from the Console still shows.
  (QOV-2353)
- `qovery_application`, `qovery_container`, `qovery_job`: saving the service settings from the
  Console no longer plans `entrypoint = "" -> null`. The Console writes an empty entrypoint,
  which means the image's entrypoint, like an omitted one. (QOV-2353)
- `qovery_cluster`: the plan warns when it removes `cronjob_override`, which disables the
  Karpenter cronjob node pool, as it does for `gpu_override`. A cronjob node pool enabled from
  the Console showed in the plan as the block being removed, without a warning. (QOV-2353)

## [0.91.0] - 2026-09-29

### Added

- `qovery_application`, `qovery_job` and `qovery_terraform_service`: the `build_settings` block
  manages the build timeout, CPU, RAM, ephemeral storage, BuildKit cache and git submodules,
  and the data sources report it. Removing the block resets the build settings to their
  defaults. A plan that sets both the block and `build.*` keys in `advanced_settings_json`
  fails; the keys keep working when the block is not set. (QOV-2233, #631)

## [0.90.0] - 2026-09-28

### Added

- `qovery_blueprint` resource and data source: a service instantiated from the Qovery service
  catalog, such as a managed database, materialized as a Terraform or Helm service.
  (QOV-2241, #630)

## [0.89.0] - 2026-09-23

### Fixed

- `qovery_git_token` data source: `organization_id` is now a required argument. It used to be
  a computed attribute that the lookup could never populate, so the data source could not
  resolve a token. The `token` attribute is now `null` instead of an empty string, because the
  Qovery API never returns it. (QOV-2031, #627)
- Waiting for a deployment, a deletion or a cluster operation now fails with a timeout error
  when the operation does not complete in time. Previously the wait returned success and
  `terraform apply` reported a resource as ready although it had not converged.
  (QOV-2299, #626)

### Security

- Secret-bearing attributes are now sensitive: `qovery_database.password` (resource and data
  source), `qovery_container_registry.config.{password,secret_access_key,scaleway_secret_key}`
  and `qovery_helm_repository.config.{password,secret_access_key,scaleway_secret_key}`.
  Terraform hides them in plan output and refuses an `output` that exposes one of them unless
  the output is declared `sensitive = true`. (QOV-2298, #625)
- The Helm values sent to the API are no longer written to the provider log. (QOV-2298, #625)

## [0.88.0] - 2026-09-21

### Fixed

- A service whose creation partially succeeded (the API created it but a later step of the
  create failed) is now recorded in the Terraform state instead of being orphaned, so the
  next apply updates it rather than creating a duplicate. Applies to `qovery_application`,
  `qovery_container`, `qovery_job`, `qovery_helm`, `qovery_terraform_service` and
  `qovery_deployment_stage`. (#624)

## [0.87.4] - 2026-09-16

### Fixed

- `qovery_terraform_service`: variable and `tfvar` path validation errors now name the
  offending variable or path. (QOV-2213)

### Security

- Bumped `google.golang.org/grpc` to 1.83.2 and `golang.org/x/net` to 0.59.0 to fix
  reported vulnerabilities. (#622)

## [0.87.2] - 2026-08-28

### Fixed

- Updated the Qovery API client so the new ongoing service status introduced by the API is
  recognised while waiting for a deployment. (#618)

## [0.87.1] - 2026-08-26

### Fixed

- Cancelling a run while the provider waits for an environment deployment now aborts the
  wait with a context error instead of hanging and keeping the state locked. (#617)

## [0.87.0] - 2026-08-20

### Added

- `qovery_cluster`: spot instances are configured per Karpenter node pool with `spot_enabled`
  on `features.karpenter.qovery_node_pools.stable_override`, `default_override` and
  `cronjob_override`. Declaring `cronjob_override` enables the dedicated cronjob node pool.
  The `qovery_cluster` data source exposes the same per-pool values. (QOV-2158, #616)
- The `AGENTIC_WORKFLOW` environment variable scope is accepted when parsing API responses.
  (QOV-2168, #616)

### Deprecated

- `qovery_cluster` `features.karpenter.spot_enabled` (resource and data source). The global
  flag is replaced by the per-node-pool values above and is removed in 1.0. (QOV-2158, #616)

### Changed

- Go toolchain upgraded to 1.26.6 (QOV-2149, #615) and `google.golang.org/grpc` to 1.82.1
  (#614).

[Unreleased]: https://github.com/qovery/terraform-provider-qovery/compare/v1.19.0...HEAD
[1.19.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.18.0...v1.19.0
[1.18.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.17.1...v1.18.0
[1.17.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.17.0...v1.17.1
[1.17.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.16.0...v1.17.0
[1.16.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.15.0...v1.16.0
[1.15.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.14.0...v1.15.0
[1.14.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.13.1...v1.14.0
[1.13.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.13.0...v1.13.1
[1.13.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.12.0...v1.13.0
[1.12.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.11.0...v1.12.0
[1.11.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.10.0...v1.11.0
[1.10.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.9.0...v1.10.0
[1.9.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.8.0...v1.9.0
[1.8.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.7.1...v1.8.0
[1.7.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.7.0...v1.7.1
[1.7.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.6.2...v1.7.0
[1.6.2]: https://github.com/qovery/terraform-provider-qovery/compare/v1.6.1...v1.6.2
[1.6.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.6.0...v1.6.1
[1.6.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.3.1...v1.4.0
[1.3.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.2.2...v1.3.0
[1.2.2]: https://github.com/qovery/terraform-provider-qovery/compare/v1.2.1...v1.2.2
[1.2.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/qovery/terraform-provider-qovery/compare/v1.0.3...v1.1.0
[1.0.3]: https://github.com/qovery/terraform-provider-qovery/compare/v1.0.2...v1.0.3
[1.0.2]: https://github.com/qovery/terraform-provider-qovery/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/qovery/terraform-provider-qovery/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/qovery/terraform-provider-qovery/compare/v0.91.0...v1.0.0
[0.91.0]: https://github.com/qovery/terraform-provider-qovery/compare/v0.90.0...v0.91.0
[0.90.0]: https://github.com/qovery/terraform-provider-qovery/compare/v0.89.0...v0.90.0
[0.89.0]: https://github.com/qovery/terraform-provider-qovery/compare/v0.88.0...v0.89.0
[0.88.0]: https://github.com/qovery/terraform-provider-qovery/compare/v0.87.4...v0.88.0
[0.87.4]: https://github.com/qovery/terraform-provider-qovery/compare/v0.87.2...v0.87.4
[0.87.2]: https://github.com/qovery/terraform-provider-qovery/compare/v0.87.1...v0.87.2
[0.87.1]: https://github.com/qovery/terraform-provider-qovery/compare/v0.87.0...v0.87.1
[0.87.0]: https://github.com/qovery/terraform-provider-qovery/compare/v0.86.1...v0.87.0
