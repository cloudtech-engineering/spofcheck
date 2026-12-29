package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-012",
			Title:       "Node pool does not repair failed nodes",
			Category:    rules.Capacity,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{gkeNodePool},
			Rationale:   "With auto-repair off, GKE leaves a node that stopped working in the pool. Its workloads move to the nodes that are left, and the pool keeps running short until someone replaces the node by hand.",
			Remediation: "Set auto_repair = true in the management block of the node pool",
			References: []string{
				docsBase + "container_node_pool#nested_management",
				"https://cloud.google.com/kubernetes-engine/docs/how-to/node-auto-repair",
			},
		},
		Fn: checkGCP012,
	})
}

func checkGCP012(r rules.Resource, _ rules.Index) rules.Result {
	has, known := rules.HasBlock(r, "management")
	if !known {
		return rules.SkippedUnknown("management")
	}
	// Absent: "Whether the nodes will be automatically repaired. Enabled by
	// default."
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_node_pool#auto_repair-1
	if !has {
		return rules.Passed()
	}
	repair, known, present := rules.GetBool(r, "management.auto_repair")
	if !known {
		return rules.SkippedUnknown("management.auto_repair")
	}
	if present && !repair {
		return rules.Failed("Node pool has auto-repair off (management.auto_repair = false). A node that stops working is not replaced, so the pool runs short until someone notices.")
	}
	return rules.Passed()
}
