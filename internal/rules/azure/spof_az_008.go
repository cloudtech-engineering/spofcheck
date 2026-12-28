package azure

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-008",
			Title:       "AKS cluster can run on one zone, one node or without an uptime SLA",
			Category:    rules.Capacity,
			Severity:    rules.High,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_kubernetes_cluster"},
			Rationale:   "The default node pool runs the system pods that keep the cluster working. If it sits in one zone or can shrink to one node, a single zone or node failure stops them. The Free tier adds no uptime SLA for the Kubernetes API server.",
			Remediation: "In default_node_pool, set zones to at least two zones and keep at least two nodes (min_count with autoscaling, otherwise node_count); set sku_tier = \"Standard\"",
			References: []string{
				registry + "kubernetes_cluster",
				"https://learn.microsoft.com/azure/aks/availability-zones-overview",
				"https://learn.microsoft.com/azure/aks/free-standard-pricing-tiers",
			},
		},
		Fn: checkAZ008,
	})
}

func checkAZ008(r rules.Resource, _ rules.Index) rules.Result {
	const pool = "default_node_pool"

	// default_node_pool is a required block; without it there is nothing to
	// judge. When the whole block is unknown, every check on it below comes
	// out undecided and only sku_tier is judged.
	if has, known := rules.HasBlock(r, pool); known && !has {
		return rules.Skipped("%s is not set", pool)
	}

	var problems, undecided []string

	// Zones. Absent: zones is optional with no default, so the node pool is
	// not spread across availability zones.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/kubernetes_cluster#zones-1
	zones, known, present := rules.GetStrings(r, pool+".zones")
	switch n := distinct(zones); {
	case !known:
		undecided = append(undecided, pool+".zones is unknown until apply")
	case !present || n == 0:
		problems = append(problems, "the default node pool has no availability zones (zones is not set)")
	case n < 2:
		problems = append(problems, "the default node pool is in "+plural(n, "availability zone", "availability zones"))
	}

	// Node count. With autoscaling the floor is min_count, otherwise
	// node_count. Before azurerm v4 the switch was named enable_auto_scaling.
	autoAttr := pool + ".auto_scaling_enabled"
	auto, known, present := rules.GetBool(r, autoAttr)
	if known && !present {
		if old, oldKnown, oldPresent := rules.GetBool(r, pool+".enable_auto_scaling"); !oldKnown || oldPresent {
			auto, known, present = old, oldKnown, oldPresent
		}
	}
	// Absent: auto_scaling_enabled is an optional boolean with no documented
	// default; the autoscaler is off unless it is requested.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/kubernetes_cluster#auto_scaling_enabled-1
	if !known {
		undecided = append(undecided, autoAttr+" is unknown until apply")
	} else {
		countAttr := pool + ".node_count"
		if present && auto {
			countAttr = pool + ".min_count"
		}
		count, cKnown, cPresent := rules.GetInt(r, countAttr)
		switch {
		case !cKnown:
			undecided = append(undecided, countAttr+" is unknown until apply")
		case !cPresent:
			// min_count and node_count have no documented default, so the
			// floor cannot be judged from the plan.
			// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/kubernetes_cluster#node_count-1
			undecided = append(undecided, countAttr+" is not set")
		case count < 2:
			problems = append(problems, "the default node pool can drop to "+plural(count, "node", "nodes")+" ("+strings.TrimPrefix(countAttr, pool+".")+" = "+itoa(count)+")")
		}
	}

	// Tier. Absent: sku_tier defaults to Free.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/kubernetes_cluster#sku_tier-1
	tier, known, present := rules.GetString(r, "sku_tier")
	switch {
	case !known:
		undecided = append(undecided, "sku_tier is unknown until apply")
	case !present || strings.EqualFold(tier, "Free"):
		problems = append(problems, "sku_tier is Free, which has no uptime SLA for the Kubernetes API server")
	}

	if len(problems) > 0 {
		return rules.Failed("AKS cluster has %s: %s.", plural(len(problems), "reliability gap", "reliability gaps"), strings.Join(problems, "; "))
	}
	if len(undecided) > 0 {
		return rules.Skipped("%s", strings.Join(undecided, "; "))
	}
	return rules.Passed()
}
