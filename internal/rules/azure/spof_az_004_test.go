package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ004(t *testing.T) {
	const pg, my = "azurerm_postgresql_flexible_server", "azurerm_mysql_flexible_server"

	runCases(t, checkAZ004, none, []ruleCase{
		{"fail: false", plan.Resource{Type: pg, Values: m{"geo_redundant_backup_enabled": false}}, rules.Fail, []string{"PostgreSQL"}},
		{"fail: absent, default is false", plan.Resource{Type: my, Values: m{}}, rules.Fail, []string{"MySQL"}},
		{"pass: true", plan.Resource{Type: pg, Values: m{"geo_redundant_backup_enabled": true}}, rules.Pass, nil},
		{"skip: unknown", plan.Resource{Type: pg, Values: m{}, Unknown: m{"geo_redundant_backup_enabled": true}}, rules.Skip, []string{"geo_redundant_backup_enabled"}},
		{"skip: read replica", plan.Resource{Type: my, Values: m{"create_mode": "Replica", "geo_redundant_backup_enabled": false}}, rules.Skip, []string{"replica"}},
	})
}
