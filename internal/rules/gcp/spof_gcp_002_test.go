package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func sqlWithBackup(backup m) m {
	return m{"settings": block(m{"backup_configuration": block(backup)})}
}

func TestGCP002(t *testing.T) {
	runCases(t, checkGCP002, plan.NewIndex(nil), []ruleCase{
		{name: "fail: enabled false", r: plan.Resource{Values: sqlWithBackup(m{"enabled": false})}, want: rules.Fail},
		{name: "fail: block present, enabled absent", r: plan.Resource{Values: sqlWithBackup(m{"start_time": "02:00"})}, want: rules.Fail},
		{name: "fail: block absent and not computed (state)", r: plan.Resource{Values: m{"settings": block(m{"backup_configuration": []any{}})}}, want: rules.Fail},
		{name: "pass: enabled true", r: plan.Resource{Values: sqlWithBackup(m{"enabled": true})}, want: rules.Pass},
		{name: "skip: block omitted and computed", r: plan.Resource{
			Values:  m{"settings": block(m{"tier": "db-f1-micro"})},
			Unknown: m{"settings": block(m{"backup_configuration": true})},
		}, want: rules.Skip},
		{name: "skip: enabled unknown", r: plan.Resource{
			Values:  sqlWithBackup(m{}),
			Unknown: sqlWithBackup(m{"enabled": true}),
		}, want: rules.Skip},
		{name: "skip: read replica", r: plan.Resource{Values: m{
			"master_instance_name": "orders",
			"settings":             block(m{"backup_configuration": block(m{"enabled": false})}),
		}}, want: rules.Skip},
	})
}
