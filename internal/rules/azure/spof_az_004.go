package azure

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-004",
			Title:       "Flexible server backups are not geo-redundant",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_postgresql_flexible_server", "azurerm_mysql_flexible_server"},
			Rationale:   "Without geo-redundant backup, the backups are stored only in the region where the server runs. If that region is lost or unreachable, there is no copy to restore the database from elsewhere.",
			Remediation: "Set geo_redundant_backup_enabled = true (this can only be chosen when the server is created, so changing it replaces the server)",
			References: []string{
				registry + "postgresql_flexible_server",
				registry + "mysql_flexible_server",
				"https://learn.microsoft.com/azure/postgresql/flexible-server/concepts-backup-restore",
			},
		},
		Fn: checkAZ004,
	})
}

func checkAZ004(r rules.Resource, _ rules.Index) rules.Result {
	if replica, known := isFlexibleServerReplica(r); !known {
		return rules.SkippedUnknown("create_mode")
	} else if replica {
		return rules.Skipped("read replica (create_mode is Replica)")
	}

	geo, known, present := rules.GetBool(r, "geo_redundant_backup_enabled")
	if !known {
		return rules.SkippedUnknown("geo_redundant_backup_enabled")
	}
	// Absent: geo_redundant_backup_enabled defaults to false on both
	// resources.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/postgresql_flexible_server#geo_redundant_backup_enabled-1
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/mysql_flexible_server#geo_redundant_backup_enabled-1
	if !present || !geo {
		return rules.Failed("%s backups are not geo-redundant. They are kept only in the server's own region, so a regional outage leaves nothing to restore from.", flexibleServerName(r))
	}
	return rules.Passed()
}
