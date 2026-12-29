package gcp

import (
	"sort"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-011",
			Title:       "Virtual machines run in a single zone",
			Category:    rules.Redundancy,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{instance},
			Rationale:   "A virtual machine lives in one zone. When every machine of a Terraform project is in the same zone, or there is only one machine, a zone outage or the loss of that machine leaves nothing running to take over.",
			Remediation: "Spread the virtual machines over two or more zones, or run them in a regional managed instance group (google_compute_region_instance_group_manager)",
			References: []string{
				docsBase + "compute_instance#zone-1",
				"https://cloud.google.com/compute/docs/regions-zones",
				"https://cloud.google.com/architecture/framework/reliability",
			},
		},
		Fn: checkGCP011,
	})
}

func checkGCP011(r rules.Resource, all rules.Index) rules.Result {
	// Absent: "If it is not provided, the provider zone is used", which is
	// not in the plan.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_instance#zone-1
	own, ok := instanceZone(r)
	if !ok {
		return rules.Skipped("zone is not known from the plan: it is unknown until apply or comes from the provider configuration")
	}

	zones := map[string]bool{}
	total, unknown := 0, 0
	for _, other := range all.ByType(instance) {
		total++
		if z, ok := instanceZone(other); ok {
			zones[z] = true
		} else {
			unknown++
		}
	}
	// Called without an index entry for r itself.
	if !zones[own] {
		zones[own] = true
		total++
	}
	if len(zones) >= 2 {
		return rules.Passed()
	}
	if unknown > 0 {
		names := make([]string, 0, len(zones))
		for z := range zones {
			names = append(names, z)
		}
		sort.Strings(names)
		return rules.Skipped("the zone of %d other virtual machines is not known from the plan, so they may or may not all be in %s", unknown, names[0])
	}
	if total == 1 {
		return rules.Failed("This is the only virtual machine in this Terraform project, and it runs in the single zone %s. If the machine or the zone fails, nothing takes over.", own)
	}
	if total == 2 {
		return rules.Failed("Both virtual machines in this Terraform project are in the zone %s. An outage of that zone stops both at once.", own)
	}
	return rules.Failed("All %d virtual machines in this Terraform project are in the zone %s. An outage of that zone stops all of them at once.", total, own)
}

// instanceZone returns the zone of a virtual machine as a plain name.
func instanceZone(r rules.Resource) (string, bool) {
	zone, known, present := rules.GetString(r, "zone")
	if !known || !present || zone == "" {
		return "", false
	}
	return lastSegment(zone), true
}
