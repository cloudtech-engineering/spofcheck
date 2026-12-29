## spofcheck report

spofcheck test · 24 resources · aws

**10 findings (5 high, 5 medium, 0 low) · 4 checks skipped**

Checked 13 of 24 resources. The other 11 are of a type no rule covers; `spofcheck inventory` lists them.

| Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|
| HIGH | SPOF-AWS-001 | `aws_db_instance.orders` | RDS instance is not Multi-AZ. An availability zone outage takes the database down. | Set multi_az = true |
| HIGH | SPOF-AWS-002 | `aws_db_instance.orders` | RDS instance has no automated backups (backup_retention_period = 0). Data cannot be restored to an earlier point in time. | Set backup_retention_period to 7 or more |
| HIGH | SPOF-AWS-004 | `module.database.aws_rds_cluster.this` | Aurora cluster has one instance (module.database.aws_rds_cluster_instance.this[0]). If it fails, there is no reader to promote and the database is down until a replacement starts. | Add a second aws_rds_cluster_instance for the cluster, in another availability zone |
| HIGH | SPOF-AWS-005 | `aws_elasticache_replication_group.sessions` | ElastiCache replication group: Multi-AZ is off. Primary and replicas can share one availability zone and fail together. | Set automatic_failover_enabled = true and multi_az_enabled = true, with at least two cache clusters |
| HIGH | SPOF-AWS-006 | `aws_nat_gateway.main` | One NAT gateway serves private subnets in three availability zones (eu-west-1a, eu-west-1b and eu-west-1c). If eu-west-1a fails, workloads in the other two zones lose outbound access. | Create one NAT gateway per availability zone and route each private subnet through the gateway in its own zone, or set availability_mode = "regional" |
| MEDIUM | SPOF-AWS-003 | `aws_db_instance.orders` | RDS instance: deletion protection is off and the final snapshot is skipped. A destroy or a forced replacement deletes the database and leaves no snapshot. | Set deletion_protection = true and skip_final_snapshot = false with a final_snapshot_identifier |
| MEDIUM | SPOF-AWS-007 | `aws_dynamodb_table.events` | DynamoDB table has point-in-time recovery turned off. Items overwritten or deleted by mistake cannot be restored. | Add a point_in_time_recovery block with enabled = true |
| MEDIUM | SPOF-AWS-008 | `aws_autoscaling_group.web` | Auto Scaling group can run with fewer than two instances (min_size = 1). One failure takes the workload down until a replacement starts. | Set the minimum (min_size, scaling_config.min_size, desired_count or the autoscaling target's min_capacity) to 2 or more |
| MEDIUM | SPOF-AWS-009 | `aws_s3_bucket.uploads` | Bucket has no versioning: it is not enabled on the bucket and no aws_s3_bucket_versioning in this Terraform project turns it on. A deleted or overwritten object cannot be restored. | Add an aws_s3_bucket_versioning resource for the bucket with status = "Enabled". If the contents can be recreated, record that under ignore in .spofcheck.yaml |
| MEDIUM | SPOF-AWS-010 | `aws_vpc_endpoint.ecr` | Interface endpoint for com.amazonaws.eu-west-1.ecr.api has network interfaces in one availability zone only (eu-west-1a). If that zone fails, nothing in the VPC can reach the service through the endpoint. | List subnets in two or more availability zones in subnet_ids |

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-AWS-001 | RDS instance is not Multi-AZ | 1 | 1 | 1 |
| SPOF-AWS-002 | RDS automated backups are disabled | 2 | 1 | 1 |
| SPOF-AWS-003 | RDS database can be deleted without a safety net | 3 | 1 | 0 |
| SPOF-AWS-004 | Aurora cluster has a single instance | 0 | 1 | 0 |
| SPOF-AWS-005 | ElastiCache replication group has no automatic Multi-AZ failover | 0 | 1 | 0 |
| SPOF-AWS-006 | One zonal NAT gateway serves several availability zones | 0 | 1 | 0 |
| SPOF-AWS-007 | DynamoDB table has no point-in-time recovery | 0 | 1 | 1 |
| SPOF-AWS-008 | Compute group can run with fewer than two instances | 1 | 1 | 1 |
| SPOF-AWS-009 | S3 bucket has no versioning | 0 | 1 | 0 |
| SPOF-AWS-010 | Interface VPC endpoint is in a single availability zone | 0 | 1 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **40/100** | 18 | 48 | 75 | 50 |

### Skipped

Checks that could not be decided from this file.

| Rule | Resource | Reason |
|---|---|---|
| SPOF-AWS-001 | `aws_db_instance.orders_replica` | read replica; the rule checks primary instances |
| SPOF-AWS-002 | `aws_db_instance.orders_replica` | read replica; backups are checked on the source instance |
| SPOF-AWS-007 | `aws_dynamodb_table.locks` | point_in_time_recovery is unknown until apply |
| SPOF-AWS-008 | `aws_autoscaling_group.workers` | min_size is unknown until apply |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
