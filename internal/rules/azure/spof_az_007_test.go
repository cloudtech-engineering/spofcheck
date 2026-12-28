package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ007(t *testing.T) {
	runCases(t, checkAZ007, none, []ruleCase{
		{"fail: false", plan.Resource{Values: m{"purge_protection_enabled": false}}, rules.Fail, nil},
		{"fail: absent, off unless requested", plan.Resource{Values: m{}}, rules.Fail, nil},
		{"fail: null", plan.Resource{Values: m{"purge_protection_enabled": nil}}, rules.Fail, nil},
		{"pass: true", plan.Resource{Values: m{"purge_protection_enabled": true}}, rules.Pass, nil},
		{"skip: unknown", plan.Resource{Values: m{}, Unknown: m{"purge_protection_enabled": true}}, rules.Skip, []string{"purge_protection_enabled"}},
	})
}
