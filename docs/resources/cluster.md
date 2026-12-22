# qovery_cluster (Resource)

Manages a Qovery cluster: the Kubernetes cluster Qovery deploys services to, on AWS (EKS), GCP (GKE), Scaleway (Kapsule), Azure (AKS) or EKS Anywhere.


## Example

-> If you're not familiar with Terraform or just want more examples, you can configure everything you need directly from the [Qovery console](https://console.qovery.com). Then, use our [Terraform exporter](https://www.qovery.com/docs/terraform-provider/exporter) feature to generate the corresponding Terraform code.

```terraform
# AWS (EKS) with Karpenter
resource "qovery_cluster" "my_cluster" {
  organization_id = qovery_organization.my_organization.id
  credentials_id  = qovery_aws_credentials.my_aws_credentials.id
  name            = "my-cluster"
  cloud_provider  = "AWS"
  region          = "us-east-2"

  features = {
    karpenter = {
      disk_size_in_gib             = 50
      default_service_architecture = "AMD64"
      qovery_node_pools = {
        # Allow as many instance families and sizes as possible: a short list makes node allocation fail more often.
        requirements = [
          {
            key      = "InstanceFamily"
            operator = "In"
            values   = ["c6i", "c7i", "m6i", "m7i", "r6i", "r7i", "t3", "t3a"]
          },
          {
            key      = "InstanceSize"
            operator = "In"
            values   = ["medium", "large", "xlarge", "2xlarge", "4xlarge"]
          },
          {
            key      = "Arch"
            operator = "In"
            values   = ["AMD64"]
          }
        ]

        # Runs the application workloads on Spot instances; the stable node pool stays on on-demand instances.
        default_override = {
          spot_enabled = true
        }
      }
    }
  }

  # Network isolation: new environments start isolated, and the monitoring namespace and two IP
  # ranges may still reach them. The ranges are documentation examples: replace them with yours.
  # Removing a key keeps its value: write false or [] to reset it.
  advanced_settings_json = jsonencode({
    "network.isolation.new_environments_isolated" = true
    "network.isolation.disable_all_policies"      = false
    "network.isolation.allowed_namespaces"        = ["monitoring"]
    "network.isolation.allowed_cidrs"             = ["192.0.2.0/24", "198.51.100.0/24"]
  })
}

# AWS (EKS) with restricted permissions: the cluster credentials have restricted permissions, and the
# deployments that need wider ones use the wide-scope credentials, which must use an assume role (STS).
resource "qovery_cluster" "my_restricted_cluster" {
  organization_id = qovery_organization.my_organization.id
  credentials_id  = qovery_aws_credentials.my_restricted_aws_credentials.id
  name            = "my-restricted-cluster"
  cloud_provider  = "AWS"
  region          = "us-east-2"

  using_wide_credentials = {
    wide_scope_cloud_account_id = qovery_aws_credentials.my_wide_aws_credentials.id
    slack_webhook_url           = var.slack_webhook_url
  }

  features = {
    karpenter = {
      disk_size_in_gib             = 50
      default_service_architecture = "AMD64"
      qovery_node_pools = {
        requirements = [
          {
            key      = "InstanceFamily"
            operator = "In"
            values   = ["c6i", "c7i", "m6i", "m7i", "r6i", "r7i", "t3", "t3a"]
          },
          {
            key      = "InstanceSize"
            operator = "In"
            values   = ["medium", "large", "xlarge", "2xlarge", "4xlarge"]
          },
          {
            key      = "Arch"
            operator = "In"
            values   = ["AMD64"]
          }
        ]
      }
    }
  }
}

# GCP (GKE Autopilot): Autopilot sizes the nodes, so instance_type, disk_size and the node counts do not apply.
resource "qovery_cluster" "my_gcp_cluster" {
  organization_id = qovery_organization.my_organization.id
  credentials_id  = qovery_gcp_credentials.my_gcp_credentials.id
  name            = "my-gcp-cluster"
  cloud_provider  = "GCP"
  region          = "europe-west9"
}

# Azure (AKS): Azure credentials are created from the Qovery Console, the provider cannot create them.
resource "qovery_cluster" "my_azure_cluster" {
  organization_id = qovery_organization.my_organization.id
  credentials_id  = var.azure_credentials_id
  name            = "my-azure-cluster"
  cloud_provider  = "AZURE"
  region          = "westeurope"
  instance_type   = "Standard_B2s_v2"
}

# Scaleway (Kapsule)
resource "qovery_cluster" "my_scaleway_cluster" {
  organization_id = qovery_organization.my_organization.id
  credentials_id  = qovery_scaleway_credentials.my_scaleway_credentials.id
  name            = "my-scaleway-cluster"
  cloud_provider  = "SCW"
  region          = "pl-waw-1"
  instance_type   = "DEV1-XL"
}

# EKS Anywhere on vSphere: Qovery manages the workloads of an existing on-premise cluster.
resource "qovery_cluster" "my_eks_anywhere_cluster" {
  organization_id = qovery_organization.my_organization.id
  credentials_id  = qovery_eks_anywhere_vsphere_credentials.my_eks_anywhere_vsphere_credentials.id
  name            = "my-eks-anywhere-cluster"
  cloud_provider  = "AWS"
  region          = "on-premise"
  kubernetes_mode = "PARTIALLY_MANAGED"
  kubeconfig      = file("${path.module}/kubeconfig.yaml")

  infrastructure_charts_parameters = {
    nginx_parameters = {
      replica_count                             = 2
      default_ssl_certificate                   = "qovery/letsencrypt-acme-qovery-cert"
      publish_status_address                    = "192.168.1.100"
      annotation_metal_lb_load_balancer_ips     = "192.168.1.100"
      annotation_external_dns_kubernetes_target = "192.168.1.100"
    }
    cert_manager_parameters = {
      kubernetes_namespace = "qovery"
    }
    metal_lb_parameters = {
      ip_address_pools = ["192.168.1.100-192.168.1.110"]
    }
  }
}
```

You can find complete examples within these repositories:
* [Deploy an Application and Database within 3 environments](https://github.com/Qovery/terraform-examples/tree/main/examples/deploy-an-application-within-3-environments)
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `cloud_provider` (String) Cloud provider of the cluster.
	- Can be: `AWS`, `AZURE`, `GCP`, `ON_PREMISE`, `SCW`.
- `credentials_id` (String) ID of the cloud provider credentials of the cluster, such as a `qovery_aws_credentials` resource.
- `name` (String) Name of the cluster.
- `organization_id` (String) ID of the organization. Changing it recreates the cluster.
- `region` (String) Region of the cluster, for example `us-east-2` on AWS, or `on-premise` for a `PARTIALLY_MANAGED` cluster.

### Optional

- `advanced_settings_json` (String) Advanced settings to override, as a JSON string built with `jsonencode()`. The [Qovery API documentation](https://api-doc.qovery.com/#tag/Clusters/operation/getDefaultClusterAdvancedSettings) lists them with their defaults. Terraform manages only the keys you set, and removing a key keeps its current value: see [Advanced settings](https://registry.terraform.io/providers/qovery/qovery/latest/docs/guides/managing-changes#advanced-settings).
- `description` (String) Description of the cluster.
- `disk_size` (Number) Disk size of the cluster nodes, in GB. Karpenter, GCP, `SELF_MANAGED` and `PARTIALLY_MANAGED` clusters ignore it, and the plan warns when it is set.
	- Default: `40`.
- `features` (Attributes) Features of the cluster: its VPC, static IPs, Karpenter and GKE KMS key. (see [below for nested schema](#nestedatt--features))
- `infrastructure_charts_parameters` (Attributes) Parameters of the infrastructure Helm charts Qovery installs on a `PARTIALLY_MANAGED` cluster, for ingress, TLS certificates and load balancing. Required for `PARTIALLY_MANAGED` clusters. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters))
- `instance_type` (String) Instance type of the cluster nodes, for example `t3a.xlarge` on AWS, `DEV1-L` on Scaleway or `Standard_B2s_v2` on Azure. Karpenter, GCP, `SELF_MANAGED` and `PARTIALLY_MANAGED` clusters ignore it, and the plan warns when it is set.
	- Default: `t3.xlarge` on AWS, `DEV1-L` on Scaleway, `Standard_DS2_v2` on Azure.
- `keda` (Attributes) KEDA configuration of the cluster: [KEDA](https://keda.sh/) enables the event-driven autoscaling of its services, including scale to zero. `PARTIALLY_MANAGED` clusters do not support it. (see [below for nested schema](#nestedatt--keda))
- `kubeconfig` (String, Sensitive) Kubeconfig of the cluster, as YAML. Required for `PARTIALLY_MANAGED` clusters.
- `kubernetes_mode` (String) How Qovery manages the Kubernetes cluster: `MANAGED` creates and operates it, `SELF_MANAGED` deploys to a cluster operated outside Qovery, and `PARTIALLY_MANAGED` deploys to an EKS Anywhere cluster.
	- Default: `MANAGED`.
- `labels_group_ids` (Set of String) IDs of the labels groups applied to the cluster's resources. Omitting it detaches every labels group. Only AWS `MANAGED` clusters support them.
- `max_running_nodes` (Number) Maximum number of nodes of the cluster. Karpenter, GCP, `SELF_MANAGED` and `PARTIALLY_MANAGED` clusters ignore it, and the plan warns when it is set.
	- Default: `10`.
- `min_running_nodes` (Number) Minimum number of nodes of the cluster. Karpenter, GCP, `SELF_MANAGED` and `PARTIALLY_MANAGED` clusters ignore it, and the plan warns when it is set.
	- Default: `3`.
- `production` (Boolean) Whether the cluster is a production cluster.
	- Default: `false`.
- `routing_table` (Attributes Set) Routes of the cluster VPC, for example to a VPN or a peered VPC. Omitting it removes every route. (see [below for nested schema](#nestedatt--routing_table))
- `secret_manager_accesses` (Attributes Set) Secret managers the cluster reads external secrets from: AWS Parameter Store, AWS Secrets Manager or GCP Secret Manager. (see [below for nested schema](#nestedatt--secret_manager_accesses))
- `state` (String) State of the cluster. `DEPLOYED` deploys it, `STOPPED` stops it, and `READY` does not deploy it.
	- Default: `DEPLOYED`.
- `using_wide_credentials` (Attributes) Restricted permissions of an AWS EKS cluster: its credentials (`credentials_id`) have restricted permissions, and the deployments that need wider ones, such as the first deployment that creates the infrastructure, use the wide-scope credentials. Without the block, restricted permissions are off. This feature is behind a feature flag and is not available by default: contact Qovery to enable it for your organization. Only allowed when `cloud_provider` is `AWS` and `kubernetes_mode` is `MANAGED`. Adding or removing the block redeploys the cluster; changing the attributes inside it does not. (see [below for nested schema](#nestedatt--using_wide_credentials))

### Read-Only

- `id` (String) ID of the cluster.
- `infrastructure_outputs` (Attributes) Outputs of the cluster infrastructure, set once the cluster is deployed. (see [below for nested schema](#nestedatt--infrastructure_outputs))

<a id="nestedatt--features"></a>
### Nested Schema for `features`

Optional:

- `existing_vpc` (Attributes) Existing AWS VPC to deploy the cluster into, instead of a VPC Qovery creates. Adding, changing or removing it after creation fails at plan time. (see [below for nested schema](#nestedatt--features--existing_vpc))
- `gcp_existing_vpc` (Attributes) Existing GCP VPC network to deploy the cluster into, instead of a network Qovery creates. Adding, changing or removing it after creation fails at plan time. (see [below for nested schema](#nestedatt--features--gcp_existing_vpc))
- `gke_kms_key` (String) Resource name of the Cloud KMS key that encrypts the boot disks, etcd, storage buckets and volumes of a GCP cluster. Setting, changing or removing it after creation fails at plan time.
- `karpenter` (Attributes) Karpenter configuration of an AWS cluster, where [Karpenter](https://karpenter.sh/) provisions the nodes. New AWS `MANAGED` clusters require it, and it cannot be added or removed after creation. (see [below for nested schema](#nestedatt--features--karpenter))
- `nat_gateways` (Attributes) Static egress IPs of the NAT gateways, on a GCP cluster. (see [below for nested schema](#nestedatt--features--nat_gateways))
- `static_ip` (Boolean) Whether the cluster nodes or NAT gateways use static IP addresses. It cannot change once an AWS, GCP or Azure cluster has been deployed.
	- Default: `false`.
- `vpc_subnet` (String) CIDR block of the VPC of an AWS `MANAGED` cluster. Changing it recreates the cluster.
	- Default: `10.0.0.0/16`.

<a id="nestedatt--features--existing_vpc"></a>
### Nested Schema for `features.existing_vpc`

Required:

- `aws_vpc_eks_id` (String) ID of the existing VPC, for example `vpc-0123456789abcdef0`.
- `eks_subnets_zone_a_ids` (List of String) IDs of the subnets of availability zone A for the EKS nodes. They must auto-assign public IPv4 addresses (`map_public_ip_on_launch = true`).
- `eks_subnets_zone_b_ids` (List of String) IDs of the subnets of availability zone B for the EKS nodes. They must auto-assign public IPv4 addresses (`map_public_ip_on_launch = true`).
- `eks_subnets_zone_c_ids` (List of String) IDs of the subnets of availability zone C for the EKS nodes. They must auto-assign public IPv4 addresses (`map_public_ip_on_launch = true`).

Optional:

- `documentdb_subnets_zone_a_ids` (List of String) IDs of the subnets of availability zone A for Amazon DocumentDB.
- `documentdb_subnets_zone_b_ids` (List of String) IDs of the subnets of availability zone B for Amazon DocumentDB.
- `documentdb_subnets_zone_c_ids` (List of String) IDs of the subnets of availability zone C for Amazon DocumentDB.
- `eks_create_nodes_in_private_subnet` (Boolean) Whether the EKS nodes run in private subnets, which reach the internet through a NAT gateway.
	- Default: `false`.
- `eks_karpenter_fargate_subnets_zone_a_ids` (List of String) IDs of the private subnets of availability zone A for EKS Fargate, which Karpenter requires. They must reach the internet through a NAT gateway.
- `eks_karpenter_fargate_subnets_zone_b_ids` (List of String) IDs of the private subnets of availability zone B for EKS Fargate, which Karpenter requires. They must reach the internet through a NAT gateway.
- `eks_karpenter_fargate_subnets_zone_c_ids` (List of String) IDs of the private subnets of availability zone C for EKS Fargate, which Karpenter requires. They must reach the internet through a NAT gateway.
- `elasticache_subnets_zone_a_ids` (List of String) IDs of the subnets of availability zone A for Amazon ElastiCache.
- `elasticache_subnets_zone_b_ids` (List of String) IDs of the subnets of availability zone B for Amazon ElastiCache.
- `elasticache_subnets_zone_c_ids` (List of String) IDs of the subnets of availability zone C for Amazon ElastiCache.
- `rds_subnets_zone_a_ids` (List of String) IDs of the subnets of availability zone A for Amazon RDS databases.
- `rds_subnets_zone_b_ids` (List of String) IDs of the subnets of availability zone B for Amazon RDS databases.
- `rds_subnets_zone_c_ids` (List of String) IDs of the subnets of availability zone C for Amazon RDS databases.


<a id="nestedatt--features--gcp_existing_vpc"></a>
### Nested Schema for `features.gcp_existing_vpc`

Required:

- `vpc_name` (String) Name of the existing VPC network, for example `my-existing-vpc`.

Optional:

- `additional_ip_range_pods_names` (List of String) Names of additional secondary IP ranges for the GKE pods.
- `ip_range_pods_name` (String) Name of the secondary IP range of the subnetwork for the GKE pods.
- `ip_range_services_name` (String) Name of the secondary IP range of the subnetwork for the GKE services.
- `private_nodes` (Boolean) Whether the GKE nodes are private, without public IP addresses.
	- Default: `false`.
- `subnetwork_name` (String) Name of the subnetwork of the VPC network for the GKE nodes.
- `vpc_project_id` (String) ID of the GCP project that owns the VPC network, when it is not the project of the credentials (Shared VPC).


<a id="nestedatt--features--karpenter"></a>
### Nested Schema for `features.karpenter`

Required:

- `default_service_architecture` (String) Default CPU architecture of the services deployed on the cluster: `AMD64` or `ARM64`.
- `disk_size_in_gib` (Number) Root disk size of the nodes Karpenter provisions, in GiB. Qovery requires at least 20 GiB.
- `qovery_node_pools` (Attributes) Node pools Karpenter provisions, and the instances they can use. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools))

Optional:

- `disk_iops` (Number) Provisioned IOPS of the gp3 root disk of the nodes Karpenter provisions, other than the GPU nodes.
- `disk_throughput` (Number) Provisioned throughput of the gp3 root disk of the nodes Karpenter provisions, other than the GPU nodes, in MB/s.

<a id="nestedatt--features--karpenter--qovery_node_pools"></a>
### Nested Schema for `features.karpenter.qovery_node_pools`

Required:

- `requirements` (Attributes List) Requirements that select the EC2 instances Karpenter can provision. Set one requirement for each key: `InstanceFamily`, `InstanceSize` and `Arch`. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--requirements))

Optional:

- `cronjob_override` (Attributes) Settings of the cronjob node pool, which runs the cron jobs and lifecycle jobs. Declaring the block enables the pool, and removing it disables the pool, which the plan warns about. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--cronjob_override))
- `default_override` (Attributes) Settings of the default node pool, which runs the application workloads. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--default_override))
- `gpu_override` (Attributes) Settings of the GPU node pool, which runs the workloads that request GPUs. Declaring the block creates the pool, and removing it deletes the pool and its nodes, which the plan warns about. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--gpu_override))
- `stable_override` (Attributes) Settings of the stable node pool, which runs the workloads that need steady availability, such as the Qovery agents. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--stable_override))

<a id="nestedatt--features--karpenter--qovery_node_pools--requirements"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.requirements`

Required:

- `key` (String) Key of the requirement: `InstanceFamily` (for example `c6i`), `InstanceSize` (for example `xlarge`) or `Arch` (`AMD64` or `ARM64`).
- `operator` (String) Operator of the requirement: `In`, which matches any of `values`.
- `values` (List of String) Values of the requirement, for example `["c6i", "m6i"]` for `InstanceFamily`.


<a id="nestedatt--features--karpenter--qovery_node_pools--cronjob_override"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.cronjob_override`

Optional:

- `consolidate_after` (String) Time Karpenter waits before it consolidates an empty or underutilized node of the cronjob node pool, for example `30s`, `10m` or `1h`. At most `24h`, written in the largest whole unit: `1h`, not `60m`.
- `consolidation` (Attributes) Window when Karpenter replaces underutilized nodes of the cronjob node pool with cheaper ones. Without it, Karpenter does not replace underutilized nodes. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--cronjob_override--consolidation))
- `limits` (Attributes) Limits on the total resources Karpenter provisions for the cronjob node pool. Qovery requires at least 6 vCPU and 6 GiB. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--cronjob_override--limits))
- `spot_enabled` (Boolean) Whether the cronjob node pool runs on EC2 Spot instances, which AWS can interrupt with a two-minute notice.
	- Default: `false`.

<a id="nestedatt--features--karpenter--qovery_node_pools--cronjob_override--consolidation"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.cronjob_override.consolidation`

Required:

- `days` (List of String) Days of the week of the window, for example `["MONDAY", "TUESDAY"]`.
- `duration` (String) Duration of the window, as `PThhHmmM`, for example `PT04H00M`.
- `enabled` (Boolean) Whether the consolidation window is active.
- `start_time` (String) Start time of the window in UTC, as `PThh:mm`, for example `PT02:00`.


<a id="nestedatt--features--karpenter--qovery_node_pools--cronjob_override--limits"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.cronjob_override.limits`

Required:

- `enabled` (Boolean) Whether Karpenter enforces the limits.
- `max_cpu_in_vcpu` (Number) Maximum total vCPUs of the cronjob node pool.
- `max_memory_in_gibibytes` (Number) Maximum total memory of the cronjob node pool, in GiB.



<a id="nestedatt--features--karpenter--qovery_node_pools--default_override"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.default_override`

Optional:

- `consolidate_after` (String) Time Karpenter waits before it consolidates an empty or underutilized node of the default node pool, for example `30s`, `10m` or `1h`. At most `24h`, written in the largest whole unit: `1h`, not `60m`.
- `limits` (Attributes) Limits on the total resources Karpenter provisions for the default node pool. Qovery requires at least 6 vCPU and 6 GiB. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--default_override--limits))
- `spot_enabled` (Boolean) Whether the default node pool runs on EC2 Spot instances, which AWS can interrupt with a two-minute notice.
	- Default: `false`.

<a id="nestedatt--features--karpenter--qovery_node_pools--default_override--limits"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.default_override.limits`

Required:

- `enabled` (Boolean) Whether Karpenter enforces the limits.
- `max_cpu_in_vcpu` (Number) Maximum total vCPUs of the default node pool.
- `max_memory_in_gibibytes` (Number) Maximum total memory of the default node pool, in GiB.



<a id="nestedatt--features--karpenter--qovery_node_pools--gpu_override"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.gpu_override`

Required:

- `disk_size_in_gib` (Number) Root disk size of the GPU nodes, in GiB. Qovery requires at least 20 GiB.
- `requirements` (Attributes List) Requirements that select the GPU instances of the GPU node pool, for example the `g5` instance family. Set one requirement for each key: `InstanceFamily`, `InstanceSize` and `Arch`. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--gpu_override--requirements))

Optional:

- `capacity_reservation_ids` (Set of String) IDs of the EC2 On-Demand Capacity Reservations the GPU nodes launch into, for example `["cr-0123456789abcdef0"]`. AWS EKS clusters only, and `spot_enabled` must be false. At most 30 IDs, each `cr-` followed by 17 lowercase hexadecimal characters. Leaving the attribute out clears the reservations saved in Qovery, including those set from the Console. Changes apply at the next cluster update: adding IDs moves no running node, and removing or changing them replaces the GPU nodes running in a reservation no longer listed, starting the new node first. A reservation that matches no launch (other zone or instance type, expired) is skipped, and the nodes fall back to on-demand capacity.
- `consolidate_after` (String) Time Karpenter waits before it consolidates an empty or underutilized node of the GPU node pool, for example `30s`, `10m` or `1h`. At most `24h`, written in the largest whole unit: `1h`, not `60m`.
- `consolidation` (Attributes) Window when Karpenter replaces underutilized nodes of the GPU node pool with cheaper ones. Without it, Karpenter does not replace underutilized nodes. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--gpu_override--consolidation))
- `disk_iops` (Number) Provisioned IOPS of the gp3 root disk of the GPU nodes.
- `disk_throughput` (Number) Provisioned throughput of the gp3 root disk of the GPU nodes, in MB/s.
- `limits` (Attributes) Limits on the total resources Karpenter provisions for the GPU node pool. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--gpu_override--limits))
- `spot_enabled` (Boolean) Whether the GPU node pool runs on EC2 Spot instances, which AWS can interrupt with a two-minute notice.
	- Default: `false`.

<a id="nestedatt--features--karpenter--qovery_node_pools--gpu_override--requirements"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.gpu_override.requirements`

Required:

- `key` (String) Key of the requirement: `InstanceFamily` (for example `c6i`), `InstanceSize` (for example `xlarge`) or `Arch` (`AMD64` or `ARM64`).
- `operator` (String) Operator of the requirement: `In`, which matches any of `values`.
- `values` (List of String) Values of the requirement, for example `["c6i", "m6i"]` for `InstanceFamily`.


<a id="nestedatt--features--karpenter--qovery_node_pools--gpu_override--consolidation"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.gpu_override.consolidation`

Required:

- `days` (List of String) Days of the week of the window, for example `["MONDAY", "TUESDAY"]`.
- `duration` (String) Duration of the window, as `PThhHmmM`, for example `PT04H00M`.
- `enabled` (Boolean) Whether the consolidation window is active.
- `start_time` (String) Start time of the window in UTC, as `PThh:mm`, for example `PT02:00`.


<a id="nestedatt--features--karpenter--qovery_node_pools--gpu_override--limits"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.gpu_override.limits`

Required:

- `enabled` (Boolean) Whether Karpenter enforces the limits.
- `max_cpu_in_vcpu` (Number) Maximum total vCPUs of the GPU node pool.
- `max_memory_in_gibibytes` (Number) Maximum total memory of the GPU node pool, in GiB.

Optional:

- `max_gpu` (Number) Maximum total number of GPUs of the GPU node pool.
	- Default: `0`.



<a id="nestedatt--features--karpenter--qovery_node_pools--stable_override"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.stable_override`

Optional:

- `consolidate_after` (String) Time Karpenter waits before it consolidates an empty or underutilized node of the stable node pool, for example `30s`, `10m` or `1h`. At most `24h`, written in the largest whole unit: `1h`, not `60m`.
- `consolidation` (Attributes) Window when Karpenter replaces underutilized nodes of the stable node pool with cheaper ones. Without it, Karpenter does not replace underutilized nodes. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--stable_override--consolidation))
- `limits` (Attributes) Limits on the total resources Karpenter provisions for the stable node pool. Qovery requires at least 6 vCPU and 6 GiB. (see [below for nested schema](#nestedatt--features--karpenter--qovery_node_pools--stable_override--limits))
- `spot_enabled` (Boolean) Whether the stable node pool runs on EC2 Spot instances, which AWS can interrupt with a two-minute notice.
	- Default: `false`.

<a id="nestedatt--features--karpenter--qovery_node_pools--stable_override--consolidation"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.stable_override.consolidation`

Required:

- `days` (List of String) Days of the week of the window, for example `["MONDAY", "TUESDAY"]`.
- `duration` (String) Duration of the window, as `PThhHmmM`, for example `PT04H00M`.
- `enabled` (Boolean) Whether the consolidation window is active.
- `start_time` (String) Start time of the window in UTC, as `PThh:mm`, for example `PT02:00`.


<a id="nestedatt--features--karpenter--qovery_node_pools--stable_override--limits"></a>
### Nested Schema for `features.karpenter.qovery_node_pools.stable_override.limits`

Required:

- `enabled` (Boolean) Whether Karpenter enforces the limits.
- `max_cpu_in_vcpu` (Number) Maximum total vCPUs of the stable node pool.
- `max_memory_in_gibibytes` (Number) Maximum total memory of the stable node pool, in GiB.





<a id="nestedatt--features--nat_gateways"></a>
### Nested Schema for `features.nat_gateways`

Optional:

- `static_ips_count` (Number) Number of static egress IPs of the NAT gateways.
	- Must be: `>= 1`.
	- Default: `1`.
- `static_ips_enabled` (Boolean) Whether the NAT gateways use reserved static egress IPs. Requires `static_ip = true`.
	- Default: `false`.



<a id="nestedatt--infrastructure_charts_parameters"></a>
### Nested Schema for `infrastructure_charts_parameters`

Optional:

- `cert_manager_parameters` (Attributes) Parameters of cert-manager, which issues the TLS certificates. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--cert_manager_parameters))
- `eks_anywhere_parameters` (Attributes) Parameters of the EKS Anywhere GitOps integration: the git repository and the path of the cluster YAML file. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters))
- `metal_lb_parameters` (Attributes) Parameters of MetalLB, the load balancer that exposes the services of the cluster. Required for `PARTIALLY_MANAGED` clusters. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--metal_lb_parameters))
- `nginx_parameters` (Attributes) Parameters of the NGINX ingress controller. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--nginx_parameters))

<a id="nestedatt--infrastructure_charts_parameters--cert_manager_parameters"></a>
### Nested Schema for `infrastructure_charts_parameters.cert_manager_parameters`

Optional:

- `kubernetes_namespace` (String) Kubernetes namespace of cert-manager, for example `cert-manager` or `qovery`.


<a id="nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters"></a>
### Nested Schema for `infrastructure_charts_parameters.eks_anywhere_parameters`

Required:

- `git_repository` (Attributes) Git repository of the EKS Anywhere configuration, which Qovery reads and updates. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters--git_repository))
- `yaml_file_path` (String) Path of the EKS Anywhere cluster YAML file in the repository, for example `clusters/prod/cluster.yaml`.

Optional:

- `cluster_backup` (Attributes) Backup of the EKS Anywhere cluster. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters--cluster_backup))

<a id="nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters--git_repository"></a>
### Nested Schema for `infrastructure_charts_parameters.eks_anywhere_parameters.git_repository`

Required:

- `git_token_id` (String) ID of the `qovery_git_token` used to access a private repository.
- `url` (String) URL of the git repository, for example `https://github.com/my-org/my-app.git`.

Optional:

- `branch` (String) Branch of the repository.
- `commit_id` (String) Commit the configuration is pinned to, instead of the latest commit of `branch`.
- `provider` (String) Git provider of the repository: `BITBUCKET`, `GITHUB` or `GITLAB`.


<a id="nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters--cluster_backup"></a>
### Nested Schema for `infrastructure_charts_parameters.eks_anywhere_parameters.cluster_backup`

Required:

- `s3` (Attributes) S3 bucket that stores the backups. (see [below for nested schema](#nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters--cluster_backup--s3))

Optional:

- `enabled` (Boolean) Whether the cluster is backed up.

<a id="nestedatt--infrastructure_charts_parameters--eks_anywhere_parameters--cluster_backup--s3"></a>
### Nested Schema for `infrastructure_charts_parameters.eks_anywhere_parameters.cluster_backup.s3`

Required:

- `bucket` (String) Name of the S3 bucket.
- `region` (String) AWS region of the S3 bucket.
- `role_arn` (String) ARN of the IAM role Qovery assumes to upload the backups.

Optional:

- `key_prefix` (String) Prefix of the keys of the backup objects.




<a id="nestedatt--infrastructure_charts_parameters--metal_lb_parameters"></a>
### Nested Schema for `infrastructure_charts_parameters.metal_lb_parameters`

Required:

- `ip_address_pools` (List of String) IP address pools of MetalLB, each an IP address or a range, for example `192.168.1.100-192.168.1.200`.


<a id="nestedatt--infrastructure_charts_parameters--nginx_parameters"></a>
### Nested Schema for `infrastructure_charts_parameters.nginx_parameters`

Optional:

- `annotation_external_dns_kubernetes_target` (String) IP address or hostname external-dns sets as the target of the DNS records, for example `192.168.1.100`.
- `annotation_metal_lb_load_balancer_ips` (String) IP address MetalLB assigns to the ingress load balancer, for example `192.168.1.100`. It must be in a MetalLB IP address pool.
- `default_ssl_certificate` (String) Default TLS certificate, as `<namespace>/<secret name>`, for example `qovery/letsencrypt-acme-qovery-cert`.
- `publish_status_address` (String) IP address the ingress status reports, which the DNS records resolve to.
- `replica_count` (Number) Number of replicas of the NGINX ingress controller.



<a id="nestedatt--keda"></a>
### Nested Schema for `keda`

Optional:

- `enabled` (Boolean) Whether KEDA is installed on the cluster.
	- Default: `false`.


<a id="nestedatt--routing_table"></a>
### Nested Schema for `routing_table`

Required:

- `description` (String) Description of the route.
- `destination` (String) Destination CIDR block of the route, for example `10.1.0.0/16`.
- `target` (String) Target of the route, for example the ID of a VPC peering connection or of a NAT gateway.


<a id="nestedatt--secret_manager_accesses"></a>
### Nested Schema for `secret_manager_accesses`

Required:

- `authentication` (Attributes) How the cluster authenticates to the secret manager. (see [below for nested schema](#nestedatt--secret_manager_accesses--authentication))
- `endpoint` (Attributes) Endpoint of the secret manager. (see [below for nested schema](#nestedatt--secret_manager_accesses--endpoint))
- `name` (String) Name of the secret manager access.

Read-Only:

- `id` (String) ID of the secret manager access.

<a id="nestedatt--secret_manager_accesses--authentication"></a>
### Nested Schema for `secret_manager_accesses.authentication`

Required:

- `type` (String) Authentication mode: `AUTOMATICALLY_CONFIGURED`, `AWS_ROLE_ARN`, `AWS_STATIC_CREDENTIALS` or `GCP_JSON_CREDENTIALS`.

Optional:

- `access_key` (String) AWS access key ID. Required when `type` is `AWS_STATIC_CREDENTIALS`.
- `assume_role_arn` (String) ARN of an IAM role that the External Secrets Operator assumes with `sts:AssumeRole` after authenticating with `role_arn`, for example to read secrets stored in another AWS account. Its trust policy must allow `role_arn`, and `role_arn` needs `sts:AssumeRole` on it. Only allowed when `type` is `AWS_ROLE_ARN`.
- `assume_role_external_id` (String) STS external ID sent when assuming `assume_role_arn`, if its trust policy requires one. Requires `assume_role_arn`. Only allowed when `type` is `AWS_ROLE_ARN`.
- `json_credentials` (String, Sensitive) JSON key of the GCP service account. Required when `type` is `GCP_JSON_CREDENTIALS`.
- `region` (String) AWS region of the static credentials. Required when `type` is `AWS_STATIC_CREDENTIALS`.
- `role_arn` (String) ARN of the IAM role the cluster assumes. Required when `type` is `AWS_ROLE_ARN`.
- `secret_key` (String, Sensitive) AWS secret access key. Required when `type` is `AWS_STATIC_CREDENTIALS`.


<a id="nestedatt--secret_manager_accesses--endpoint"></a>
### Nested Schema for `secret_manager_accesses.endpoint`

Required:

- `region` (String) Region of the secret manager.
- `type` (String) Type of the secret manager: `AWS_PARAMETER_STORE`, `AWS_SECRET_MANAGER` or `GCP_SECRET_MANAGER`.

Optional:

- `project_id` (String) ID of the GCP project of the secret manager. Required when `type` is `GCP_SECRET_MANAGER`.



<a id="nestedatt--using_wide_credentials"></a>
### Nested Schema for `using_wide_credentials`

Required:

- `wide_scope_cloud_account_id` (String) ID of the wide-scope AWS credentials, such as a `qovery_aws_credentials` resource. They must use an assume role (STS), not a static access key.

Optional:

- `slack_webhook_url` (String, Sensitive) Slack incoming webhook URL of the wide-scope credentials, on `https://hooks.slack.com`. The API never returns it: a refresh keeps the configured URL, and an import stores the mask `https://hooks.slack.com/services/XXXXXXXXXXX`.

Read-Only:

- `require_wide_access_to_deploy` (Boolean) Whether the next deployment of the cluster needs the wide-scope credentials. Set by Qovery, it cannot be configured.


<a id="nestedatt--infrastructure_outputs"></a>
### Nested Schema for `infrastructure_outputs`

Read-Only:

- `cluster_arn` (String) ARN of the EKS cluster, on AWS.
- `cluster_name` (String) Name of the Kubernetes cluster at the cloud provider.
- `cluster_oidc_issuer` (String) OIDC issuer URL of the cluster, on AWS and Azure, for example to grant IAM roles to service accounts.
- `cluster_self_link` (String) Self link of the GKE cluster, on GCP.
- `vpc_id` (String) ID of the VPC of the cluster, on AWS.
## Import
```shell
terraform import qovery_cluster.my_cluster "<organization_id>,<cluster_id>"
```