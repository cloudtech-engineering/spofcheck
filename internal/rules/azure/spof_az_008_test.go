package azure

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ008(t *testing.T) {
	aks := func(tier any, pool m) m {
		v := m{"default_node_pool": []any{pool}}
		if tier != nil {
			v["sku_tier"] = tier
		}
		return v
	}
	zones3 := []any{"1", "2", "3"}
	good := m{"zones": zones3, "auto_scaling_enabled": true, "min_count": 3.0, "max_count": 6.0}

	runCases(t, checkAZ008, none, []ruleCase{
		{"fail: everything wrong, one finding", plan.Resource{Values: aks("Free", m{"zones": []any{"1"}, "node_count": 1.0})}, rules.Fail,
			[]string{"3 reliability gaps", "1 availability zone", "1 node (node_count = 1)", "sku_tier is Free"}},
		{"fail: defaults only (no zones, tier absent means Free)", plan.Resource{Values: aks(nil, m{"node_count": 3.0})}, rules.Fail,
			[]string{"2 reliability gaps", "zones is not set", "sku_tier is Free"}},
		{"fail: only the tier", plan.Resource{Values: aks("Free", good)}, rules.Fail, []string{"1 reliability gap:", "sku_tier is Free"}},
		{"fail: autoscaling floor of one", plan.Resource{Values: aks("Standard", m{"zones": zones3, "auto_scaling_enabled": true, "min_count": 1.0, "node_count": 3.0})}, rules.Fail,
			[]string{"min_count = 1"}},
		{"fail: pre-v4 attribute name enable_auto_scaling", plan.Resource{Values: aks("Standard", m{"zones": zones3, "enable_auto_scaling": true, "min_count": 1.0, "node_count": 3.0})}, rules.Fail,
			[]string{"min_count = 1"}},
		{"fail: autoscaling off, min_count ignored", plan.Resource{Values: aks("Standard", m{"zones": zones3, "auto_scaling_enabled": false, "min_count": nil, "node_count": 1.0})}, rules.Fail,
			[]string{"node_count = 1"}},
		{"fail: known problem reported although another value is unknown", plan.Resource{
			Values:  aks("Standard", m{"zones": []any{"1"}}),
			Unknown: m{"default_node_pool": []any{m{"node_count": true}}},
		}, rules.Fail, []string{"1 reliability gap:", "1 availability zone"}},
		{"pass: autoscaling", plan.Resource{Values: aks("Standard", good)}, rules.Pass, nil},
		{"pass: fixed size, Premium", plan.Resource{Values: aks("Premium", m{"zones": []any{"1", "2"}, "node_count": 2.0})}, rules.Pass, nil},
		{"pass: pre-v4 autoscaling", plan.Resource{Values: aks("Standard", m{"zones": zones3, "enable_auto_scaling": true, "min_count": 2.0, "node_count": 1.0})}, rules.Pass, nil},
		{"skip: zones unknown, rest fine", plan.Resource{
			Values:  aks("Standard", m{"node_count": 3.0}),
			Unknown: m{"default_node_pool": []any{m{"zones": true}}},
		}, rules.Skip, []string{"default_node_pool.zones is unknown until apply"}},
		{"skip: sku_tier unknown, rest fine", plan.Resource{Values: aks(nil, good), Unknown: m{"sku_tier": true}}, rules.Skip, []string{"sku_tier"}},
		{"skip: min_count unknown", plan.Resource{
			Values:  aks("Standard", m{"zones": zones3, "auto_scaling_enabled": true}),
			Unknown: m{"default_node_pool": []any{m{"min_count": true}}},
		}, rules.Skip, []string{"default_node_pool.min_count"}},
		{"skip: autoscaling switch unknown", plan.Resource{
			Values:  aks("Standard", m{"zones": zones3, "node_count": 1.0}),
			Unknown: m{"default_node_pool": []any{m{"auto_scaling_enabled": true}}},
		}, rules.Skip, []string{"default_node_pool.auto_scaling_enabled"}},
		{"skip: node_count absent, no documented default", plan.Resource{Values: aks("Standard", m{"zones": zones3})}, rules.Skip, []string{"node_count is not set"}},
		{"skip: whole node pool unknown", plan.Resource{Values: m{"sku_tier": "Standard"}, Unknown: m{"default_node_pool": true}}, rules.Skip, []string{"default_node_pool"}},
		{"fail: whole node pool unknown, tier known", plan.Resource{Values: m{"sku_tier": "Free"}, Unknown: m{"default_node_pool": true}}, rules.Fail, []string{"1 reliability gap:"}},
		{"skip: node pool missing", plan.Resource{Values: m{"sku_tier": "Free"}}, rules.Skip, []string{"default_node_pool is not set"}},
	})
}

func TestAZ008MessageIsOneSentence(t *testing.T) {
	got := checkAZ008(plan.Resource{Values: m{
		"sku_tier":          "Free",
		"default_node_pool": []any{m{"zones": nil, "node_count": 1.0}},
	}}, none)
	if n := strings.Count(got.Message, "; "); n != 2 {
		t.Errorf("want three problems separated by semicolons, got %q", got.Message)
	}
}
