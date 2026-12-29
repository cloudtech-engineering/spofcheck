## spofcheck report

spofcheck test · 25 resources · aws

**0 findings (0 high, 0 medium, 0 low)**

Checked 11 of 25 resources. The other 14 are of a type no rule covers; `spofcheck inventory` lists them.

No findings.

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-AWS-001 | RDS instance is not Multi-AZ | 1 | 0 | 0 |
| SPOF-AWS-002 | RDS automated backups are disabled | 2 | 0 | 0 |
| SPOF-AWS-003 | RDS database can be deleted without a safety net | 2 | 0 | 0 |
| SPOF-AWS-004 | Aurora cluster has a single instance | 1 | 0 | 0 |
| SPOF-AWS-005 | ElastiCache replication group has no automatic Multi-AZ failover | 1 | 0 | 0 |
| SPOF-AWS-006 | One zonal NAT gateway serves several availability zones | 2 | 0 | 0 |
| SPOF-AWS-007 | DynamoDB table has no point-in-time recovery | 1 | 0 | 0 |
| SPOF-AWS-008 | Compute group can run with fewer than two instances | 3 | 0 | 0 |
| SPOF-AWS-009 | S3 bucket has no versioning | 1 | 0 | 0 |
| SPOF-AWS-010 | Interface VPC endpoint is in a single availability zone | 1 | 0 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **100/100** | 100 | 100 | 100 | 100 |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
