package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ005(t *testing.T) {
	tests := []ruleCase{
		{"fail: LRS", plan.Resource{Values: m{"account_replication_type": "LRS"}}, rules.Fail, []string{"LRS"}},
		{"skip: absent, the attribute is required and has no default", plan.Resource{Values: m{}}, rules.Skip, []string{"account_replication_type"}},
		{"skip: unknown", plan.Resource{Values: m{}, Unknown: m{"account_replication_type": true}}, rules.Skip, []string{"account_replication_type"}},
	}
	for _, v := range []string{"GRS", "RAGRS", "ZRS", "GZRS", "RAGZRS"} {
		tests = append(tests, ruleCase{"pass: " + v, plan.Resource{Values: m{"account_replication_type": v}}, rules.Pass, nil})
	}
	runCases(t, checkAZ005, none, tests)
}
