package azure

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-003",
			Title:       "Flexible server has no zone-redundant high availability",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_postgresql_flexible_server", "azurerm_mysql_flexible_server"},
			Rationale:   "Without high availability the database is a single server: when it or its zone fails, the database is down until Azure restores it. With SameZone mode the standby sits in the same zone, which covers a server failure but not a zone outage.",
			Remediation: "Add a high_availability block with mode = \"ZoneRedundant\"",
			References: []string{
				registry + "postgresql_flexible_server",
				registry + "mysql_flexible_server",
				"https://learn.microsoft.com/azure/reliability/reliability-azure-database-postgresql",
			},
		},
		Fn: checkAZ003,
	})
}

func checkAZ003(r rules.Resource, _ rules.Index) rules.Result {
	if replica, known := isFlexibleServerReplica(r); !known {
		return rules.SkippedUnknown("create_mode")
	} else if replica {
		return rules.Skipped("read replica (create_mode is Replica)")
	}

	name := flexibleServerName(r)
	has, known := rules.HasBlock(r, "high_availability")
	if !known {
		return rules.SkippedUnknown("high_availability")
	}
	// Absent: high_availability is an optional block, and without it the
	// server has no standby.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/postgresql_flexible_server#high_availability-1
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/mysql_flexible_server#high_availability-1
	if !has {
		return rules.Failed("%s has no high_availability block. There is no standby, so a server or zone failure takes the database down.", name)
	}

	mode, known, present := rules.GetString(r, "high_availability.mode")
	if !known {
		return rules.SkippedUnknown("high_availability.mode")
	}
	// mode is required inside the block; the documented values are SameZone
	// and ZoneRedundant.
	switch {
	case !present:
		return rules.Skipped("high_availability.mode is not set")
	case mode == "ZoneRedundant":
		return rules.Passed()
	case mode == "SameZone":
		return rules.Failed("%s uses high_availability mode SameZone. The standby is in the same zone as the primary, so the database survives a node failure but not a zone outage.", name)
	}
	return rules.Skipped("high_availability.mode has a value this rule does not know (%s)", mode)
}
