package azure

import (
	"strconv"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const registry = "https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/"

// plural returns "1 entry" or "3 entries" style counts.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func itoa(n int) string { return strconv.Itoa(n) }

// isFlexibleServerReplica reports whether a PostgreSQL or MySQL flexible
// server is created as a read replica. A replica is not the primary copy of
// the data, and Azure does not offer high availability or its own backups on
// a replica, so the rules about the primary do not apply to it.
// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/postgresql_flexible_server#create_mode-1
func isFlexibleServerReplica(r rules.Resource) (replica, known bool) {
	mode, known, present := rules.GetString(r, "create_mode")
	if !known {
		return false, false
	}
	// Absent: create_mode is Default, an ordinary primary server.
	return present && strings.EqualFold(mode, "Replica"), true
}

// flexibleServerName returns the product name for messages.
func flexibleServerName(r rules.Resource) string {
	if r.Type == "azurerm_mysql_flexible_server" {
		return "MySQL flexible server"
	}
	return "PostgreSQL flexible server"
}
