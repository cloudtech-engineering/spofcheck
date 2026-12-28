package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ001(t *testing.T) {
	avset := plan.Resource{Address: "azurerm_availability_set.app", Type: "azurerm_availability_set", Values: m{}}
	all := plan.NewIndex([]plan.Resource{avset})
	const vm = "azurerm_linux_virtual_machine"

	runCases(t, checkAZ001, all, []ruleCase{
		{"fail: nothing set (absent, no default placement)", plan.Resource{Type: vm, Values: m{}}, rules.Fail, nil},
		{"fail: all null or empty", plan.Resource{Type: vm, Values: m{"zone": nil, "availability_set_id": "", "virtual_machine_scale_set_id": nil}}, rules.Fail, nil},
		{"pass: zone", plan.Resource{Type: vm, Values: m{"zone": "2"}}, rules.Pass, nil},
		{"pass: availability set", plan.Resource{Type: "azurerm_windows_virtual_machine", Values: m{"availability_set_id": "/subscriptions/0000/availabilitySets/app"}}, rules.Pass, nil},
		{"pass: scale set", plan.Resource{Type: vm, Values: m{"virtual_machine_scale_set_id": "/subscriptions/0000/virtualMachineScaleSets/app"}}, rules.Pass, nil},
		{"pass: availability set created in the same plan", plan.Resource{
			Type: vm, Values: m{}, Unknown: m{"availability_set_id": true},
			Refs: map[string][]string{"availability_set_id": {"azurerm_availability_set.app"}},
		}, rules.Pass, nil},
		{"pass: zone known although another attribute is unknown", plan.Resource{Type: vm, Values: m{"zone": "1"}, Unknown: m{"availability_set_id": true}}, rules.Pass, nil},
		{"skip: zone unknown", plan.Resource{Type: vm, Values: m{}, Unknown: m{"zone": true}}, rules.Skip, []string{"zone"}},
		{"skip: availability set unknown, from a module output", plan.Resource{
			Type: vm, Values: m{}, Unknown: m{"availability_set_id": true},
			Refs: map[string][]string{"availability_set_id": {plan.UnresolvedPrefix + "module.compute.availability_set_id"}},
		}, rules.Skip, []string{"availability_set_id"}},
	})
}
