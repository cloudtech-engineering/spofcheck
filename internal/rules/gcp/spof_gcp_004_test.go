package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP004(t *testing.T) {
	runCases(t, checkGCP004, plan.NewIndex(nil), []ruleCase{
		{name: "fail: explicitly false", r: plan.Resource{Values: m{"deletion_protection": false}}, want: rules.Fail},
		{name: "pass: true", r: plan.Resource{Values: m{"deletion_protection": true}}, want: rules.Pass},
		{name: "pass: absent, default is protected", r: plan.Resource{Values: m{}}, want: rules.Pass},
		{name: "skip: unknown", r: plan.Resource{Values: m{}, Unknown: m{"deletion_protection": true}}, want: rules.Skip, msg: "deletion_protection"},
	})
}
