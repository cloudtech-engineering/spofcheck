package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ003(t *testing.T) {
	const pg, my = "azurerm_postgresql_flexible_server", "azurerm_mysql_flexible_server"
	ha := func(mode string) m { return m{"high_availability": []any{m{"mode": mode}}} }

	runCases(t, checkAZ003, none, []ruleCase{
		{"fail: block absent, no standby by default", plan.Resource{Type: pg, Values: m{}}, rules.Fail, []string{"PostgreSQL", "no high_availability block"}},
		{"fail: block empty list", plan.Resource{Type: my, Values: m{"high_availability": []any{}}}, rules.Fail, []string{"MySQL"}},
		{"fail: SameZone", plan.Resource{Type: pg, Values: ha("SameZone")}, rules.Fail, []string{"SameZone", "survives a node failure but not a zone outage"}},
		{"pass: ZoneRedundant", plan.Resource{Type: my, Values: ha("ZoneRedundant")}, rules.Pass, nil},
		{"skip: block unknown", plan.Resource{Type: pg, Values: m{}, Unknown: m{"high_availability": true}}, rules.Skip, []string{"high_availability"}},
		{"skip: mode unknown", plan.Resource{
			Type: pg, Values: m{"high_availability": []any{m{}}},
			Unknown: m{"high_availability": []any{m{"mode": true}}},
		}, rules.Skip, []string{"high_availability.mode"}},
		{"skip: read replica", plan.Resource{Type: pg, Values: m{"create_mode": "Replica"}}, rules.Skip, []string{"replica"}},
		{"skip: create_mode unknown", plan.Resource{Type: pg, Values: m{}, Unknown: m{"create_mode": true}}, rules.Skip, []string{"create_mode"}},
		{"skip: mode this rule does not know", plan.Resource{Type: pg, Values: ha("Other")}, rules.Skip, nil},
	})
}
