## spofcheck report

spofcheck test · 20 resources · google

**10 findings (4 high, 6 medium, 0 low) · 9 checks skipped**

| Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|
| HIGH | SPOF-GCP-001 | `google_sql_database_instance.orders` | Cloud SQL instance is zonal, with no standby in another zone. A zone outage takes the database down. | Set availability_type = "REGIONAL" in the settings block |
| HIGH | SPOF-GCP-002 | `google_sql_database_instance.reporting` | Cloud SQL instance has automated backups turned off. There is nothing to restore from if the data is damaged or deleted. | Add a backup_configuration block with enabled = true to the settings block |
| HIGH | SPOF-GCP-005 | `module.gke.google_container_cluster.main` | GKE cluster is multi-zonal: the nodes are spread over several zones, but the control plane is still in the single zone europe-west1-b. An outage of that zone makes the Kubernetes API unavailable. | Set location to a region (for example europe-west1) instead of a zone; this replaces the cluster |
| HIGH | SPOF-GCP-006 | `google_redis_instance.cache` | Redis instance is Basic tier: a single node with no replica. A node failure or a zone outage takes the cache down and loses its contents. | Set tier = "STANDARD_HA" |
| MEDIUM | SPOF-GCP-003 | `google_sql_database_instance.orders` | Cloud SQL instance has backups but point-in-time recovery is off. A restore loses everything written since the last backup. | Set point_in_time_recovery_enabled = true (PostgreSQL, SQL Server) or binary_log_enabled = true (MySQL) in the backup_configuration block |
| MEDIUM | SPOF-GCP-004 | `google_sql_database_instance.orders` | Cloud SQL instance has deletion_protection set to false. One terraform destroy or forced replacement deletes it. | Set deletion_protection = true, or remove the line |
| MEDIUM | SPOF-GCP-007 | `google_storage_bucket.uploads` | Bucket has soft delete disabled (retention_duration_seconds = 0) and object versioning off. A deleted or overwritten object cannot be restored. | Add a versioning block with enabled = true, or remove retention_duration_seconds = 0 from soft_delete_policy |
| MEDIUM | SPOF-GCP-008 | `google_compute_instance_group_manager.worker` | Managed instance group is zonal: every instance is in one zone. A zone outage removes all of them at once. | Use google_compute_region_instance_group_manager instead of a zonal group, and keep the minimum size (target_size, autoscaler min_replicas, or node pool minimum across all zones) at two or more |
| MEDIUM | SPOF-GCP-008 | `google_compute_region_instance_group_manager.web` | Regional managed instance group has a fixed size of 1 instance (target_size = 1) and no autoscaler. One instance failure leaves no capacity. | Use google_compute_region_instance_group_manager instead of a zonal group, and keep the minimum size (target_size, autoscaler min_replicas, or node pool minimum across all zones) at two or more |
| MEDIUM | SPOF-GCP-008 | `module.gke.google_container_node_pool.batch` | Node pool can be scaled in to 0 nodes in total (autoscaling.min_node_count = 0 per zone). When that node fails or is upgraded, its workloads have nowhere to run. | Use google_compute_region_instance_group_manager instead of a zonal group, and keep the minimum size (target_size, autoscaler min_replicas, or node pool minimum across all zones) at two or more |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **60/100** | 57 | 59 | 80 | 50 |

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
