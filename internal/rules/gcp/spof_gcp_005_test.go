package gcp

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP005(t *testing.T) {
	runCases(t, checkGCP005, plan.NewIndex(nil), []ruleCase{
		{name: "fail: zonal", r: plan.Resource{Values: m{"location": "europe-west1-b"}}, want: rules.Fail, msg: "is zonal"},
		{name: "fail: zonal, node_locations computed", r: plan.Resource{
			Values:  m{"location": "europe-west1-b"},
			Unknown: m{"node_locations": true},
		}, want: rules.Fail, msg: "is zonal"},
		{name: "fail: multi-zonal, control plane still single", r: plan.Resource{Values: m{
			"location":       "europe-west1-b",
			"node_locations": []any{"europe-west1-c", "europe-west1-d"},
		}}, want: rules.Fail, msg: "control plane is still in the single zone"},
		{name: "pass: regional", r: plan.Resource{Values: m{"location": "europe-west1"}}, want: rules.Pass},
		{name: "skip: location unknown", r: plan.Resource{Values: m{}, Unknown: m{"location": true}}, want: rules.Skip, msg: "location"},
		{name: "skip: location absent, no documented default", r: plan.Resource{Values: m{}}, want: rules.Skip},
	})
}

func TestGCP005MultiZonalMessageSaysNodesAreSpread(t *testing.T) {
	got := checkGCP005(plan.Resource{Values: m{
		"location":       "us-central1-a",
		"node_locations": []any{"us-central1-b"},
	}}, plan.NewIndex(nil))
	if !strings.Contains(got.Message, "nodes are spread") {
		t.Errorf("message %q does not say the nodes are spread", got.Message)
	}
}
