## spofcheck report

spofcheck test · 12 resources · azurerm

**8 findings (3 high, 5 medium, 0 low) · 2 checks skipped**

Checked 11 of 12 resources. The other 1 is of a type no rule covers; `spofcheck inventory` lists them.

| Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|
| HIGH | SPOF-AZ-002 | `azurerm_linux_virtual_machine_scale_set.web` | Scale set uses 1 availability zone. An outage of that zone stops every instance at once. | Set zones to at least two availability zones, for example zones = ["1", "2", "3"] |
| HIGH | SPOF-AZ-003 | `module.database.azurerm_postgresql_flexible_server.orders` | PostgreSQL flexible server uses high_availability mode SameZone. The standby is in the same zone as the primary, so the database survives a node failure but not a zone outage. | Add a high_availability block with mode = "ZoneRedundant" |
| HIGH | SPOF-AZ-008 | `azurerm_kubernetes_cluster.main` | AKS cluster has 3 reliability gaps: the default node pool has no availability zones (zones is not set); the default node pool can drop to 1 node (node_count = 1); sku_tier is Free, which has no uptime SLA for the Kubernetes API server. | In default_node_pool, set zones to at least two zones and keep at least two nodes (min_count with autoscaling, otherwise node_count); set sku_tier = "Standard" |
| MEDIUM | SPOF-AZ-001 | `azurerm_linux_virtual_machine.bastion` | Virtual machine has no zone, availability_set_id or virtual_machine_scale_set_id. Azure gives no placement guarantee, so a host failure or planned maintenance can take it down together with its peers. | Set zone to an availability zone, or place the machine in an availability set (availability_set_id) or a flexible scale set (virtual_machine_scale_set_id) |
| MEDIUM | SPOF-AZ-004 | `module.database.azurerm_postgresql_flexible_server.orders` | PostgreSQL flexible server backups are not geo-redundant. They are kept only in the server's own region, so a regional outage leaves nothing to restore from. | Set geo_redundant_backup_enabled = true (this can only be chosen when the server is created, so changing it replaces the server) |
| MEDIUM | SPOF-AZ-005 | `azurerm_storage_account.logs` | Storage account uses account_replication_type LRS. All copies of the data are in one datacenter. | Set account_replication_type to ZRS, GRS, RAGRS, GZRS or RAGZRS |
| MEDIUM | SPOF-AZ-006 | `azurerm_storage_account.logs` | Storage account has no blob versioning and no blob delete_retention_policy. A blob that is overwritten or deleted cannot be recovered. | In blob_properties, set versioning_enabled = true or add a delete_retention_policy block |
| MEDIUM | SPOF-AZ-007 | `azurerm_key_vault.main` | Key Vault has no purge protection. A deleted vault, key or secret can be purged permanently before the retention period ends. | Set purge_protection_enabled = true (it cannot be turned off again once enabled) |

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-AZ-001 | Virtual machine has no availability zone, availability set or scale set | 2 | 1 | 0 |
| SPOF-AZ-002 | Scale set is not spread across availability zones | 0 | 1 | 1 |
| SPOF-AZ-003 | Flexible server has no zone-redundant high availability | 1 | 1 | 0 |
| SPOF-AZ-004 | Flexible server backups are not geo-redundant | 1 | 1 | 0 |
| SPOF-AZ-005 | Storage account is locally redundant | 1 | 1 | 0 |
| SPOF-AZ-006 | Storage account has neither blob versioning nor blob soft delete | 0 | 1 | 1 |
| SPOF-AZ-007 | Key Vault has no purge protection | 0 | 1 | 0 |
| SPOF-AZ-008 | AKS cluster can run on one zone, one node or without an uptime SLA | 0 | 1 | 0 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **36/100** | 47 | 33 | 0 | 0 |

### Skipped

Checks that could not be decided from this file.

| Rule | Resource | Reason |
|---|---|---|
| SPOF-AZ-002 | `azurerm_windows_virtual_machine_scale_set.workers` | zones is unknown until apply |
| SPOF-AZ-006 | `azurerm_storage_account.assets` | blob_properties.versioning_enabled is unknown until apply |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
