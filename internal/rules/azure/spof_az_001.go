package azure

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-001",
			Title:       "Virtual machine has no availability zone, availability set or scale set",
			Category:    rules.Redundancy,
			Severity:    rules.Medium,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_linux_virtual_machine", "azurerm_windows_virtual_machine"},
			Rationale:   "A virtual machine with no availability zone, availability set or scale set is placed wherever Azure chooses, with no guarantee that it sits apart from the other machines doing the same job. One host failure or one round of planned maintenance can take all of them down together.",
			Remediation: "Set zone to an availability zone, or place the machine in an availability set (availability_set_id) or a flexible scale set (virtual_machine_scale_set_id)",
			References: []string{
				registry + "linux_virtual_machine",
				registry + "windows_virtual_machine",
				"https://learn.microsoft.com/azure/virtual-machines/availability",
			},
		},
		Fn: checkAZ001,
	})
}

func checkAZ001(r rules.Resource, all rules.Index) rules.Result {
	// attribute -> the resource type it points at, where there is one.
	placements := []struct{ attr, target string }{
		{"zone", ""},
		{"availability_set_id", "azurerm_availability_set"},
		{"virtual_machine_scale_set_id", "azurerm_orchestrated_virtual_machine_scale_set"},
	}
	unknown := ""
	for _, p := range placements {
		v, known, present := rules.GetString(r, p.attr)
		if known && present && v != "" {
			return rules.Passed()
		}
		if known {
			continue
		}
		// The ID of a set created in the same plan is unknown until apply,
		// but the configuration says which resource it comes from.
		if p.target != "" {
			if found, ok := all.Related(r, p.attr, p.target); ok && len(found) > 0 {
				return rules.Passed()
			}
		}
		if unknown == "" {
			unknown = p.attr
		}
	}
	if unknown != "" {
		return rules.SkippedUnknown(unknown)
	}
	// Absent: all three are optional with no default, so the machine is a
	// regional deployment with no placement guarantee.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/linux_virtual_machine#zone-1
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/windows_virtual_machine#zone-1
	return rules.Failed("Virtual machine has no zone, availability_set_id or virtual_machine_scale_set_id. Azure gives no placement guarantee, so a host failure or planned maintenance can take it down together with its peers.")
}
