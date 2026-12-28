package azure

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-002",
			Title:       "Scale set is not spread across availability zones",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_linux_virtual_machine_scale_set", "azurerm_windows_virtual_machine_scale_set"},
			Rationale:   "A scale set with fewer than two availability zones keeps every instance in the same zone or datacenter. An outage there stops all instances at once, however many there are.",
			Remediation: "Set zones to at least two availability zones, for example zones = [\"1\", \"2\", \"3\"]",
			References: []string{
				registry + "linux_virtual_machine_scale_set",
				registry + "windows_virtual_machine_scale_set",
				"https://learn.microsoft.com/azure/virtual-machine-scale-sets/virtual-machine-scale-sets-use-availability-zones",
			},
		},
		Fn: checkAZ002,
	})
}

func checkAZ002(r rules.Resource, _ rules.Index) rules.Result {
	zones, known, present := rules.GetStrings(r, "zones")
	if !known {
		return rules.SkippedUnknown("zones")
	}
	// Absent: zones is optional with no default, so the scale set is
	// regional and not spread across zones.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/linux_virtual_machine_scale_set#zones-1
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/windows_virtual_machine_scale_set#zones-1
	if !present || len(zones) == 0 {
		return rules.Failed("Scale set has no availability zones (zones is not set). A zone outage can stop every instance at once.")
	}
	if n := distinct(zones); n < 2 {
		return rules.Failed("Scale set uses %s. An outage of that zone stops every instance at once.", plural(n, "availability zone", "availability zones"))
	}
	return rules.Passed()
}

func distinct(s []string) int {
	seen := map[string]bool{}
	for _, v := range s {
		seen[v] = true
	}
	return len(seen)
}
