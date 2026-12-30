## spofcheck report

spofcheck test · 2 stacks · 15 resources · aws

**5 findings (3 high, 2 medium, 0 low) · 2 in non-production stacks · 2 checks skipped**

Checked 9 of 15 resources. The other 6 are of a type no rule covers; `spofcheck inventory` lists them.

| Stack | Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|---|
| prod | HIGH | SPOF-AWS-001 | `module.orders.aws_db_instance.this` | RDS instance is not Multi-AZ. An availability zone outage takes the database down. | Set multi_az = true |
| prod | MEDIUM | SPOF-AWS-009 | `aws_s3_bucket.uploads` | Bucket has no versioning: it is not enabled on the bucket and no aws_s3_bucket_versioning in this Terraform project turns it on. A deleted or overwritten object cannot be restored. | Add an aws_s3_bucket_versioning resource for the bucket with status = "Enabled". If the contents can be recreated, record that under ignore in .spofcheck.yaml |
| prod | MEDIUM | SPOF-AWS-010 | `aws_vpc_endpoint.ecr` | Interface endpoint for com.amazonaws.eu-west-1.ecr.api has network interfaces in one availability zone only (eu-west-1a). If that zone fails, nothing in the VPC can reach the service through the endpoint. | List subnets in two or more availability zones in subnet_ids |

### Findings in non-production stacks

These stacks have "dev", "test", "qa" or "staging" in their name. The risks are real, but in a development, test, QA or staging environment they may be a deliberate choice. If they are, record them under `ignore` in `.spofcheck.yaml`.

| Stack | Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|---|
| dev | HIGH | SPOF-AWS-002 | `module.orders.aws_db_instance.this` | RDS instance has no automated backups (backup_retention_period = 0). Data cannot be restored to an earlier point in time. | Set backup_retention_period to 7 or more |
| dev | HIGH | SPOF-AWS-005 | `aws_elasticache_replication_group.cache` | ElastiCache replication group: automatic failover is off and Multi-AZ is off. If the primary node or its zone fails, the cache stays down until a replica is promoted by hand. The code does not decide how many of this resource there are (count or for_each): the finding holds for each one that exists. | Set automatic_failover_enabled = true and multi_az_enabled = true, with at least two cache clusters |

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-AWS-001 | RDS instance is not Multi-AZ | 1 | 1 | 0 |
| SPOF-AWS-002 | RDS automated backups are disabled | 1 | 1 | 0 |
| SPOF-AWS-003 | RDS database can be deleted without a safety net | 2 | 0 | 0 |
| SPOF-AWS-005 | ElastiCache replication group has no automatic Multi-AZ failover | 0 | 1 | 0 |
| SPOF-AWS-007 | DynamoDB table has no point-in-time recovery | 1 | 0 | 0 |
| SPOF-AWS-008 | Compute group can run with fewer than two instances | 0 | 0 | 1 |
| SPOF-AWS-009 | S3 bucket has no versioning | 1 | 1 | 1 |
| SPOF-AWS-010 | Interface VPC endpoint is in a single availability zone | 0 | 1 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **51/100** | 28 | 58 | 100 | n/a |

### Stacks

| Stack | Score | High | Medium | Low | Skipped |
|---|---|---|---|---|---|
| prod | 56 | 1 | 2 | 0 | 1 |
| dev (non-production) | 44 | 2 | 0 | 0 | 1 |

### Skipped

Checks that could not be decided from the code.

| Rule | Resource | Reason |
|---|---|---|
| SPOF-AWS-009 | `aws_s3_bucket.scratch`  [dev] | module.network could not be read, and it may hold resources this check depends on |
| SPOF-AWS-008 | `aws_autoscaling_group.web`  [prod] | min_size is not a fixed value in the code |

### Code scan

spofcheck read the *.tf files and ran nothing. It reports what the code itself fixes, using the defaults of variables and the values in terraform.tfvars and *.auto.tfvars. Values given on the command line or by a pipeline are not seen.

2 checks were skipped; each is listed with its reason. Where the reason is a value the code does not fix (it comes from a variable, a module, a data source or another resource), a scan of the plan or of the state decides the check. The state also shows what is deployed, not only what is written:

```
terraform show -json > state.json && spofcheck scan state.json
```

1 module was not read because the source is not on disk (dev: module.network). `terraform get` downloads modules without touching the backend; run it and scan again to include them.

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
