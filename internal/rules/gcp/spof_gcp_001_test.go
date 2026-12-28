package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP001(t *testing.T) {
	runCases(t, checkGCP001, plan.NewIndex(nil), []ruleCase{
		{name: "fail: ZONAL", r: plan.Resource{Values: m{"settings": block(m{"availability_type": "ZONAL"})}}, want: rules.Fail},
		{name: "fail: absent, default is ZONAL", r: plan.Resource{Values: m{"settings": block(m{"tier": "db-f1-micro"})}}, want: rules.Fail},
		{name: "pass: REGIONAL", r: plan.Resource{Values: m{"settings": block(m{"availability_type": "REGIONAL"})}}, want: rules.Pass},
		{name: "skip: omitted and computed", r: plan.Resource{
			Values:  m{"settings": block(m{"tier": "db-f1-micro"})},
			Unknown: m{"settings": block(m{"availability_type": true})},
		}, want: rules.Skip, msg: "settings.availability_type"},
		{name: "skip: whole settings block unknown", r: plan.Resource{Values: m{}, Unknown: m{"settings": true}}, want: rules.Skip},
		{name: "skip: read replica", r: plan.Resource{Values: m{
			"master_instance_name": "orders",
			"settings":             block(m{"availability_type": "ZONAL"}),
		}}, want: rules.Skip, msg: "read replica"},
		{name: "skip: master_instance_name unknown", r: plan.Resource{
			Values:  m{"settings": block(m{"availability_type": "ZONAL"})},
			Unknown: m{"master_instance_name": true},
		}, want: rules.Skip},
	})
}
