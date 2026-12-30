## spofcheck report

spofcheck test · 5 stacks · 15 resources · aws, google

**7 findings (4 high, 3 medium, 0 low) · 2 in non-production stacks**

Checked 7 of 15 resources. The other 8 are of a type no rule covers; `spofcheck inventory` lists them.

| Stack | Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|---|
| aws/prod/eu-central-1/network | HIGH | SPOF-AWS-006 | `aws_nat_gateway.main` | One NAT gateway serves private subnets in two availability zones (eu-central-1a and eu-central-1b). If eu-central-1a fails, workloads in the other zone lose outbound access. | Create one NAT gateway per availability zone and route each private subnet through the gateway in its own zone, or set availability_mode = "regional" |
| gcp/platform/europe-west4/cloudsql | HIGH | SPOF-GCP-001 | `google_sql_database_instance.console` | Cloud SQL instance is zonal, with no standby in another zone. A zone outage takes the database down. | Set availability_type = "REGIONAL" in the settings block |
| gcp/platform/europe-west4/cloudsql | MEDIUM | SPOF-GCP-003 | `google_sql_database_instance.console` | Cloud SQL instance has backups but point-in-time recovery is off. A restore loses everything written since the last backup. | Set point_in_time_recovery_enabled = true (PostgreSQL, SQL Server) or binary_log_enabled = true (MySQL) in the backup_configuration block |
| gcp/platform/europe-west4/gke | HIGH | SPOF-GCP-005 | `google_container_cluster.prod` | GKE cluster is zonal: the control plane and, by default, the nodes are in the single zone europe-west4-a. An outage of that zone takes the cluster down. | Set location to a region (for example europe-west1) instead of a zone; this replaces the cluster |
| gcp/platform/europe-west4/gke | MEDIUM | SPOF-GCP-008 | `google_container_node_pool.default` | Node pool has a fixed size of 1 node in total (node_count = 1 in its only zone). When that node fails or is upgraded, its workloads have nowhere to run. | Keep the minimum size at two or more (node pool minimum across all zones, target_size or autoscaler min_replicas); for an instance group, also use google_compute_region_instance_group_manager instead of a zonal group |

### Findings in non-production stacks

These stacks have "dev", "test", "qa" or "staging" in their name. The risks are real, but in a development, test, QA or staging environment they may be a deliberate choice. If they are, record them under `ignore` in `.spofcheck.yaml`.

| Stack | Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|---|
| gcp/cloud-dev/europe-west4/gke | HIGH | SPOF-GCP-005 | `google_container_cluster.sandbox` | GKE cluster is zonal: the control plane and, by default, the nodes are in the single zone europe-west4-a. An outage of that zone takes the cluster down. | Set location to a region (for example europe-west1) instead of a zone; this replaces the cluster |
| gcp/cloud-dev/europe-west4/gke | MEDIUM | SPOF-GCP-008 | `google_container_node_pool.default` | Node pool has a fixed size of 1 node in total (node_count = 1 in its only zone). When that node fails or is upgraded, its workloads have nowhere to run. | Keep the minimum size at two or more (node pool minimum across all zones, target_size or autoscaler min_replicas); for an instance group, also use google_compute_region_instance_group_manager instead of a zonal group |

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-AWS-006 | One zonal NAT gateway serves several availability zones | 0 | 1 | 0 |
| SPOF-GCP-001 | Cloud SQL instance is not highly available | 1 | 1 | 0 |
| SPOF-GCP-002 | Cloud SQL instance has no automated backups | 2 | 0 | 0 |
| SPOF-GCP-003 | Cloud SQL instance has no point-in-time recovery | 1 | 1 | 0 |
| SPOF-GCP-004 | Cloud SQL instance can be destroyed by Terraform | 2 | 0 | 0 |
| SPOF-GCP-005 | GKE cluster is zonal | 0 | 2 | 0 |
| SPOF-GCP-008 | Instance group or node pool can be down to a single zone or a single instance | 0 | 2 | 0 |
| SPOF-GCP-012 | Node pool does not repair failed nodes | 2 | 0 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **51/100** | 20 | 81 | 100 | 50 |

### Stacks

| Stack | Score | High | Medium | Low | Skipped |
|---|---|---|---|---|---|
| gcp/platform/europe-west4/cloudsql | 75 | 1 | 1 | 0 | 0 |
| gcp/platform/europe-west4/gke | 27 | 1 | 1 | 0 | 0 |
| aws/prod/eu-central-1/network | 0 | 1 | 0 | 0 | 0 |
| gcp/cloud-dev/europe-west4/gke (non-production) | 27 | 1 | 1 | 0 | 0 |

1 other stack with no findings: 1 contains nothing spofcheck checks.

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
