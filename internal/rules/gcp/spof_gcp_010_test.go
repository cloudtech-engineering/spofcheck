package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP010(t *testing.T) {
	sched := func(v m) m { return m{"scheduling": []any{v}} }
	runCases(t, checkGCP010, plan.NewIndex(nil), []ruleCase{
		{name: "fail: preemptible", r: plan.Resource{Values: sched(m{"preemptible": true, "automatic_restart": false, "provisioning_model": "STANDARD"})}, want: rules.Fail, msg: "preemptible"},
		{name: "fail: spot", r: plan.Resource{Values: sched(m{"preemptible": true, "automatic_restart": false, "provisioning_model": "SPOT"})}, want: rules.Fail, msg: "SPOT"},
		{name: "fail: automatic_restart off", r: plan.Resource{Values: sched(m{"preemptible": false, "automatic_restart": false})}, want: rules.Fail, msg: "automatic_restart"},
		{name: "pass: standard machine, as in state", r: plan.Resource{Values: sched(m{"preemptible": false, "automatic_restart": true, "provisioning_model": "STANDARD", "on_host_maintenance": "MIGRATE"})}, want: rules.Pass},
		{name: "pass: block absent, defaults apply", r: plan.Resource{Values: m{}}, want: rules.Pass},
		{name: "pass: empty block list", r: plan.Resource{Values: m{"scheduling": []any{}}}, want: rules.Pass},
		{name: "pass: block without these arguments", r: plan.Resource{Values: sched(m{"on_host_maintenance": "MIGRATE"})}, want: rules.Pass},
		{name: "skip: block unknown", r: plan.Resource{Values: m{}, Unknown: m{"scheduling": true}}, want: rules.Skip, msg: "scheduling"},
		{name: "skip: preemptible unknown", r: plan.Resource{Values: sched(m{}), Unknown: m{"scheduling": []any{m{"preemptible": true}}}}, want: rules.Skip, msg: "preemptible"},
		{name: "skip: automatic_restart unknown", r: plan.Resource{Values: sched(m{"preemptible": false}), Unknown: m{"scheduling": []any{m{"automatic_restart": true}}}}, want: rules.Skip, msg: "automatic_restart"},
	})
}
