package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP006(t *testing.T) {
	runCases(t, checkGCP006, plan.NewIndex(nil), []ruleCase{
		{name: "fail: BASIC", r: plan.Resource{Values: m{"tier": "BASIC"}}, want: rules.Fail},
		{name: "fail: absent, default is BASIC", r: plan.Resource{Values: m{}}, want: rules.Fail},
		{name: "pass: STANDARD_HA", r: plan.Resource{Values: m{"tier": "STANDARD_HA"}}, want: rules.Pass},
		{name: "skip: unknown", r: plan.Resource{Values: m{}, Unknown: m{"tier": true}}, want: rules.Skip, msg: "tier"},
		{name: "skip: unrecognised tier", r: plan.Resource{Values: m{"tier": "SOMETHING_NEW"}}, want: rules.Skip},
	})
}
