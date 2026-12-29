package gcp

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-009",
			Title:       "Persistent disk has no snapshot schedule",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{disk},
			Rationale:   "A persistent disk without a snapshot schedule has no copy of its data. If the disk is deleted, corrupted or lost with its zone, whatever was on it is gone.",
			Remediation: "Create a google_compute_resource_policy with a snapshot_schedule_policy and attach it to the disk with google_compute_disk_resource_policy_attachment",
			References: []string{
				docsBase + "compute_disk#resource_policies-1",
				docsBase + "compute_disk_resource_policy_attachment",
				"https://cloud.google.com/compute/docs/disks/scheduled-snapshots",
			},
		},
		Fn: checkGCP009,
	})
}

func checkGCP009(r rules.Resource, all rules.Index) rules.Result {
	// resource_policies holds the schedules applied to the disk. It is
	// computed when omitted, so on a new disk it is unknown although nobody
	// wrote it; the attachment resources below then decide.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_disk#resource_policies-1
	policies, known, _ := rules.GetStrings(r, "resource_policies")
	if !known && !rules.OmittedInConfig(r, "resource_policies") {
		return rules.SkippedUnknown("resource_policies")
	}
	if known && len(policies) > 0 {
		return rules.Passed()
	}

	name, nameKnown, namePresent := rules.GetString(r, "name")
	zone, zoneKnown, zonePresent := rules.GetString(r, "zone")
	certain := true
	for _, a := range all.ByType(diskAttachment) {
		if len(a.Refs["disk"]) > 0 {
			found, ok := all.Related(a, "disk", disk)
			for _, f := range found {
				if f.Address == r.Address {
					return rules.Passed()
				}
			}
			if !ok {
				certain = false
			}
			continue
		}
		// No reference in the configuration: a literal name, or state input.
		target, known, present := rules.GetString(a, "disk")
		if !known || !nameKnown || !namePresent {
			certain = false
			continue
		}
		if !present || (target != name && !strings.HasSuffix(target, "/"+name)) {
			continue
		}
		// Two disks may share a name in different zones.
		az, azKnown, azPresent := rules.GetString(a, "zone")
		if zoneKnown && zonePresent && azKnown && azPresent && lastSegment(az) != lastSegment(zone) {
			continue
		}
		return rules.Passed()
	}
	if !certain {
		return rules.Skipped("cannot tell from the plan whether a snapshot schedule is attached to this disk")
	}
	return rules.Failed("Disk has no snapshot schedule attached to it in this Terraform project. If the disk is deleted, corrupted or lost with its zone, there is no copy of its data to restore.")
}
