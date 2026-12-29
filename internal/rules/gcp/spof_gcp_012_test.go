package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP012(t *testing.T) {
	mgmt := func(v m) m { return m{"management": []any{v}} }
	runCases(t, checkGCP012, plan.NewIndex(nil), []ruleCase{
		{name: "fail: auto_repair off", r: plan.Resource{Values: mgmt(m{"auto_repair": false, "auto_upgrade": true})}, want: rules.Fail, msg: "auto_repair"},
		{name: "pass: auto_repair on", r: plan.Resource{Values: mgmt(m{"auto_repair": true, "auto_upgrade": false})}, want: rules.Pass},
		{name: "pass: block absent, enabled by default", r: plan.Resource{Values: m{}}, want: rules.Pass},
		{name: "pass: block without auto_repair", r: plan.Resource{Values: mgmt(m{"auto_upgrade": true})}, want: rules.Pass},
		{name: "skip: block unknown", r: plan.Resource{Values: m{}, Unknown: m{"management": true}}, want: rules.Skip, msg: "management"},
		{name: "skip: auto_repair unknown", r: plan.Resource{Values: mgmt(m{}), Unknown: m{"management": []any{m{"auto_repair": true}}}}, want: rules.Skip, msg: "auto_repair"},
	})
}
