## spofcheck report

spofcheck test · 4 stacks · 13 resources · aws, google

**5 findings (3 high, 2 medium, 0 low)**

| Stack | Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|---|
| aws/prod/eu-central-1/network | HIGH | SPOF-AWS-006 | `aws_nat_gateway.main` | One NAT gateway serves private subnets in two availability zones (eu-central-1a and eu-central-1b). If eu-central-1a fails, workloads in the other zone lose outbound access. | Create one NAT gateway per availability zone and route each private subnet through the gateway in its own zone, or set availability_mode = "regional" |
| gcp/platform/europe-west4/cloudsql | HIGH | SPOF-GCP-001 | `google_sql_database_instance.console` | Cloud SQL instance is zonal, with no standby in another zone. A zone outage takes the database down. | Set availability_type = "REGIONAL" in the settings block |
| gcp/platform/europe-west4/cloudsql | MEDIUM | SPOF-GCP-003 | `google_sql_database_instance.console` | Cloud SQL instance has backups but point-in-time recovery is off. A restore loses everything written since the last backup. | Set point_in_time_recovery_enabled = true (PostgreSQL, SQL Server) or binary_log_enabled = true (MySQL) in the backup_configuration block |
| gcp/platform/europe-west4/gke | HIGH | SPOF-GCP-005 | `google_container_cluster.prod` | GKE cluster is zonal: the control plane and, by default, the nodes are in the single zone europe-west4-a. An outage of that zone takes the cluster down. | Set location to a region (for example europe-west1) instead of a zone; this replaces the cluster |
| gcp/platform/europe-west4/gke | MEDIUM | SPOF-GCP-008 | `google_container_node_pool.default` | Node pool has a fixed size of 1 node in total (node_count = 1 in its only zone). When that node fails or is upgraded, its workloads have nowhere to run. | Use google_compute_region_instance_group_manager instead of a zonal group, and keep the minimum size (target_size, autoscaler min_replicas, or node pool minimum across all zones) at two or more |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **53/100** | 25 | 81 | 100 | 0 |

### Stacks

| Stack | Resources | Score | High | Medium | Low | Skipped |
|---|---|---|---|---|---|---|
| aws/dev/global/iam | 1 | n/a | 0 | 0 | 0 | 0 |
| aws/prod/eu-central-1/network | 8 | 0 | 1 | 0 | 0 | 0 |
| gcp/platform/europe-west4/cloudsql | 2 | 75 | 1 | 1 | 0 | 0 |
| gcp/platform/europe-west4/gke | 2 | 0 | 1 | 1 | 0 | 0 |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
