package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP007(t *testing.T) {
	softOff := block(m{"retention_duration_seconds": float64(0)})
	softOn := block(m{"retention_duration_seconds": float64(604800)})
	runCases(t, checkGCP007, plan.NewIndex(nil), []ruleCase{
		{name: "fail: soft delete 0, versioning false", r: plan.Resource{Values: m{
			"versioning": block(m{"enabled": false}), "soft_delete_policy": softOff,
		}}, want: rules.Fail},
		{name: "fail: soft delete 0, no versioning block", r: plan.Resource{Values: m{
			"versioning": []any{}, "soft_delete_policy": softOff,
		}}, want: rules.Fail},
		{name: "pass: versioning on, soft delete 0", r: plan.Resource{Values: m{
			"versioning": block(m{"enabled": true}), "soft_delete_policy": softOff,
		}}, want: rules.Pass},
		{name: "pass: versioning on, soft delete computed", r: plan.Resource{
			Values:  m{"versioning": block(m{"enabled": true})},
			Unknown: m{"soft_delete_policy": true},
		}, want: rules.Pass},
		{name: "pass: soft delete kept, versioning off", r: plan.Resource{Values: m{
			"versioning": block(m{"enabled": false}), "soft_delete_policy": softOn,
		}}, want: rules.Pass},
		{name: "pass: soft delete kept, versioning computed", r: plan.Resource{
			Values:  m{"soft_delete_policy": softOn},
			Unknown: m{"versioning": true},
		}, want: rules.Pass},
		{name: "pass: both absent, service default keeps soft delete", r: plan.Resource{Values: m{}}, want: rules.Pass},
		{name: "pass: soft delete block without duration, default 604800", r: plan.Resource{Values: m{
			"soft_delete_policy": block(m{}),
		}}, want: rules.Pass},
		{name: "skip: soft delete computed, versioning off", r: plan.Resource{
			Values:  m{"versioning": block(m{"enabled": false})},
			Unknown: m{"soft_delete_policy": true},
		}, want: rules.Skip, msg: "soft_delete_policy"},
		{name: "skip: both computed", r: plan.Resource{
			Values:  m{},
			Unknown: m{"soft_delete_policy": true, "versioning": true},
		}, want: rules.Skip},
		{name: "skip: soft delete 0, versioning computed", r: plan.Resource{
			Values:  m{"soft_delete_policy": softOff},
			Unknown: m{"versioning": true},
		}, want: rules.Skip, msg: "versioning"},
		{name: "skip: duration unknown", r: plan.Resource{
			Values:  m{"soft_delete_policy": block(m{})},
			Unknown: m{"soft_delete_policy": block(m{"retention_duration_seconds": true})},
		}, want: rules.Skip},
	})
}
