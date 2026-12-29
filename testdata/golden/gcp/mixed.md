## spofcheck report

spofcheck test · 25 resources · google

**15 findings (4 high, 11 medium, 0 low) · 9 checks skipped**

Checked 23 of 25 resources. The other 2 are of a type no rule covers; `spofcheck inventory` lists them.

| Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|
| HIGH | SPOF-GCP-001 | `google_sql_database_instance.orders` | Cloud SQL instance is zonal, with no standby in another zone. A zone outage takes the database down. | Set availability_type = "REGIONAL" in the settings block |
| HIGH | SPOF-GCP-002 | `google_sql_database_instance.reporting` | Cloud SQL instance has automated backups turned off. There is nothing to restore from if the data is damaged or deleted. | Add a backup_configuration block with enabled = true to the settings block |
| HIGH | SPOF-GCP-005 | `module.gke.google_container_cluster.main` | GKE cluster is multi-zonal: the nodes are spread over several zones, but the control plane is still in the single zone europe-west1-b. An outage of that zone makes the Kubernetes API unavailable. | Set location to a region (for example europe-west1) instead of a zone; this replaces the cluster |
| HIGH | SPOF-GCP-006 | `google_redis_instance.cache` | Redis instance is Basic tier: a single node with no replica. A node failure or a zone outage takes the cache down and loses its contents. | Set tier = "STANDARD_HA" |
| MEDIUM | SPOF-GCP-003 | `google_sql_database_instance.orders` | Cloud SQL instance has backups but point-in-time recovery is off. A restore loses everything written since the last backup. | Set point_in_time_recovery_enabled = true (PostgreSQL, SQL Server) or binary_log_enabled = true (MySQL) in the backup_configuration block |
| MEDIUM | SPOF-GCP-004 | `google_sql_database_instance.orders` | Cloud SQL instance has deletion_protection set to false. One terraform destroy or forced replacement deletes it. | Set deletion_protection = true, or remove the line |
| MEDIUM | SPOF-GCP-007 | `google_storage_bucket.uploads` | Bucket has soft delete disabled (retention_duration_seconds = 0) and object versioning off. A deleted or overwritten object cannot be restored. | Add a versioning block with enabled = true, or remove retention_duration_seconds = 0 from soft_delete_policy |
| MEDIUM | SPOF-GCP-008 | `google_compute_instance_group_manager.worker` | Managed instance group is zonal: every instance is in one zone. A zone outage removes all of them at once. | Keep the minimum size at two or more (node pool minimum across all zones, target_size or autoscaler min_replicas); for an instance group, also use google_compute_region_instance_group_manager instead of a zonal group |
| MEDIUM | SPOF-GCP-008 | `google_compute_region_instance_group_manager.web` | Regional managed instance group has a fixed size of 1 instance (target_size = 1) and no autoscaler. One instance failure leaves no capacity. | Keep the minimum size at two or more (node pool minimum across all zones, target_size or autoscaler min_replicas); for an instance group, also use google_compute_region_instance_group_manager instead of a zonal group |
| MEDIUM | SPOF-GCP-008 | `module.gke.google_container_node_pool.batch` | Node pool can be scaled in to 0 nodes in total (autoscaling.min_node_count = 0 per zone). When that node fails or is upgraded, its workloads have nowhere to run. | Keep the minimum size at two or more (node pool minimum across all zones, target_size or autoscaler min_replicas); for an instance group, also use google_compute_region_instance_group_manager instead of a zonal group |
| MEDIUM | SPOF-GCP-009 | `google_compute_disk.data` | Disk has no snapshot schedule attached to it in this Terraform project. If the disk is deleted, corrupted or lost with its zone, there is no copy of its data to restore. | Create a google_compute_resource_policy with a snapshot_schedule_policy and attach it to the disk with google_compute_disk_resource_policy_attachment |
| MEDIUM | SPOF-GCP-010 | `google_compute_instance.bastion` | Virtual machine is preemptible (scheduling.preemptible = true). Compute Engine can stop it at any moment, and nothing recreates a machine that is not in a managed instance group. | In the scheduling block set automatic_restart = true and do not use preemptible or the SPOT provisioning model, or run the workload in a managed instance group |
| MEDIUM | SPOF-GCP-011 | `google_compute_instance.bastion` | All 2 virtual machines in this Terraform project are in the zone europe-west1-b. An outage of that zone stops all of them at once. | Spread the virtual machines over two or more zones, or run them in a regional managed instance group (google_compute_region_instance_group_manager) |
| MEDIUM | SPOF-GCP-011 | `google_compute_instance.runner` | All 2 virtual machines in this Terraform project are in the zone europe-west1-b. An outage of that zone stops all of them at once. | Spread the virtual machines over two or more zones, or run them in a regional managed instance group (google_compute_region_instance_group_manager) |
| MEDIUM | SPOF-GCP-012 | `google_container_node_pool.edge` | Node pool has auto-repair off (management.auto_repair = false). A node that stops working is not replaced, so the pool runs short until someone notices. | Set auto_repair = true in the management block of the node pool |

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-GCP-001 | Cloud SQL instance is not highly available | 2 | 1 | 2 |
| SPOF-GCP-002 | Cloud SQL instance has no automated backups | 2 | 1 | 2 |
| SPOF-GCP-003 | Cloud SQL instance has no point-in-time recovery | 1 | 1 | 3 |
| SPOF-GCP-004 | Cloud SQL instance can be destroyed by Terraform | 4 | 1 | 0 |
| SPOF-GCP-005 | GKE cluster is zonal | 1 | 1 | 0 |
| SPOF-GCP-006 | Memorystore for Redis instance has no replica | 1 | 1 | 0 |
| SPOF-GCP-007 | Storage bucket has neither versioning nor soft delete | 1 | 1 | 1 |
| SPOF-GCP-008 | Instance group or node pool can be down to a single zone or a single instance | 3 | 3 | 1 |
| SPOF-GCP-009 | Persistent disk has no snapshot schedule | 1 | 1 | 0 |
| SPOF-GCP-010 | Virtual machine is preemptible or is not restarted after a failure | 1 | 1 | 0 |
| SPOF-GCP-011 | Virtual machines run in a single zone | 0 | 2 | 0 |
| SPOF-GCP-012 | Node pool does not repair failed nodes | 2 | 1 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **57/100** | 49 | 58 | 80 | 56 |

### Skipped

Checks that could not be decided from this file.

| Rule | Resource | Reason |
|---|---|---|
| SPOF-GCP-001 | `google_sql_database_instance.orders_replica` | read replica of orders |
| SPOF-GCP-001 | `google_sql_database_instance.scratch` | settings.availability_type is unknown until apply |
| SPOF-GCP-002 | `google_sql_database_instance.orders_replica` | read replica of orders |
| SPOF-GCP-002 | `google_sql_database_instance.scratch` | settings.backup_configuration.enabled is unknown until apply |
| SPOF-GCP-003 | `google_sql_database_instance.orders_replica` | read replica of orders |
| SPOF-GCP-003 | `google_sql_database_instance.reporting` | automated backups are not enabled, see SPOF-GCP-002 |
| SPOF-GCP-003 | `google_sql_database_instance.scratch` | settings.backup_configuration.enabled is unknown until apply |
| SPOF-GCP-007 | `google_storage_bucket.logs` | soft_delete_policy is unknown until apply |
| SPOF-GCP-008 | `google_compute_region_instance_group_manager.batch` | target_size is unknown until apply |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
