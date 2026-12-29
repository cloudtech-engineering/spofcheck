## spofcheck report

spofcheck test · 14 resources · google

**0 findings (0 high, 0 medium, 0 low)**

Checked 13 of 14 resources. The other 1 is of a type no rule covers; `spofcheck inventory` lists them.

No findings.

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-GCP-001 | Cloud SQL instance is not highly available | 2 | 0 | 0 |
| SPOF-GCP-002 | Cloud SQL instance has no automated backups | 2 | 0 | 0 |
| SPOF-GCP-003 | Cloud SQL instance has no point-in-time recovery | 2 | 0 | 0 |
| SPOF-GCP-004 | Cloud SQL instance can be destroyed by Terraform | 2 | 0 | 0 |
| SPOF-GCP-005 | GKE cluster is zonal | 1 | 0 | 0 |
| SPOF-GCP-006 | Memorystore for Redis instance has no replica | 1 | 0 | 0 |
| SPOF-GCP-007 | Storage bucket has neither versioning nor soft delete | 2 | 0 | 0 |
| SPOF-GCP-008 | Instance group or node pool can be down to a single zone or a single instance | 4 | 0 | 0 |
| SPOF-GCP-009 | Persistent disk has no snapshot schedule | 1 | 0 | 0 |
| SPOF-GCP-010 | Virtual machine is preemptible or is not restarted after a failure | 2 | 0 | 0 |
| SPOF-GCP-011 | Virtual machines run in a single zone | 2 | 0 | 0 |
| SPOF-GCP-012 | Node pool does not repair failed nodes | 2 | 0 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **100/100** | 100 | 100 | 100 | 100 |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
