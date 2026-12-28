package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ002(t *testing.T) {
	runCases(t, checkAZ002, none, []ruleCase{
		{"fail: one zone", plan.Resource{Values: m{"zones": []any{"1"}}}, rules.Fail, []string{"1 availability zone"}},
		{"fail: zones absent, no default", plan.Resource{Values: m{}}, rules.Fail, []string{"zones is not set"}},
		{"fail: zones null", plan.Resource{Values: m{"zones": nil}}, rules.Fail, nil},
		{"fail: zones empty", plan.Resource{Values: m{"zones": []any{}}}, rules.Fail, nil},
		{"pass: two zones", plan.Resource{Values: m{"zones": []any{"1", "2"}}}, rules.Pass, nil},
		{"pass: three zones", plan.Resource{Values: m{"zones": []any{"1", "2", "3"}}, Unknown: m{"zones": []any{false, false, false}}}, rules.Pass, nil},
		{"skip: zones unknown", plan.Resource{Values: m{}, Unknown: m{"zones": true}}, rules.Skip, []string{"zones"}},
	})
}
