package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-010",
			Title:       "Virtual machine is preemptible or is not restarted after a failure",
			Category:    rules.Redundancy,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{instance},
			Rationale:   "Compute Engine can stop a Spot or preemptible virtual machine at any moment, and a machine with automatic restart off stays down after a host failure. A virtual machine defined on its own, outside a managed instance group, is not recreated by anything.",
			Remediation: "In the scheduling block set automatic_restart = true and do not use preemptible or the SPOT provisioning model, or run the workload in a managed instance group",
			References: []string{
				docsBase + "compute_instance#nested_scheduling",
				"https://cloud.google.com/compute/docs/instances/setting-vm-host-options",
				"https://cloud.google.com/compute/docs/instances/spot",
			},
		},
		Fn: checkGCP010,
	})
}

func checkGCP010(r rules.Resource, _ rules.Index) rules.Result {
	const block = "scheduling."
	has, known := rules.HasBlock(r, "scheduling")
	if !known {
		return rules.SkippedUnknown("scheduling")
	}
	// Absent: preemptible "Defaults to false", automatic_restart "Defaults
	// to true", and the provisioning model is standard.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_instance#nested_scheduling
	if !has {
		return rules.Passed()
	}

	model, known, present := rules.GetString(r, block+"provisioning_model")
	if !known {
		return rules.SkippedUnknown(block + "provisioning_model")
	}
	if present && model == "SPOT" {
		return rules.Failed("Virtual machine is a Spot instance (%sprovisioning_model = \"SPOT\"). Compute Engine can stop it at any moment, and nothing recreates a machine that is not in a managed instance group.", block)
	}
	preemptible, known, present := rules.GetBool(r, block+"preemptible")
	if !known {
		return rules.SkippedUnknown(block + "preemptible")
	}
	if present && preemptible {
		return rules.Failed("Virtual machine is preemptible (%spreemptible = true). Compute Engine can stop it at any moment, and nothing recreates a machine that is not in a managed instance group.", block)
	}
	restart, known, present := rules.GetBool(r, block+"automatic_restart")
	if !known {
		return rules.SkippedUnknown(block + "automatic_restart")
	}
	if present && !restart {
		return rules.Failed("Virtual machine is not restarted when Compute Engine stops it (%sautomatic_restart = false). After a host failure it stays down until someone starts it.", block)
	}
	return rules.Passed()
}
