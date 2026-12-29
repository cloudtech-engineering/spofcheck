## spofcheck report

spofcheck test · 9 resources · azurerm

**0 findings (0 high, 0 medium, 0 low)**

Checked all 9 resources.

No findings.

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-AZ-001 | Virtual machine has no availability zone, availability set or scale set | 2 | 0 | 0 |
| SPOF-AZ-002 | Scale set is not spread across availability zones | 2 | 0 | 0 |
| SPOF-AZ-003 | Flexible server has no zone-redundant high availability | 2 | 0 | 0 |
| SPOF-AZ-004 | Flexible server backups are not geo-redundant | 2 | 0 | 0 |
| SPOF-AZ-005 | Storage account is locally redundant | 1 | 0 | 0 |
| SPOF-AZ-006 | Storage account has neither blob versioning nor blob soft delete | 1 | 0 | 0 |
| SPOF-AZ-007 | Key Vault has no purge protection | 1 | 0 | 0 |
| SPOF-AZ-008 | AKS cluster can run on one zone, one node or without an uptime SLA | 1 | 0 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **100/100** | 100 | 100 | 100 | 100 |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
