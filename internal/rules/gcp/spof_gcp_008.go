package gcp

import (
	"strconv"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-008",
			Title:       "Instance group or node pool can be down to a single zone or a single instance",
			Category:    rules.Capacity,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{zonalMIG, regionalMIG, gkeNodePool},
			Rationale:   "A group whose instances are all in one zone disappears with that zone. A group or node pool that can shrink to one instance has no spare capacity when that instance fails or is replaced during an upgrade.",
			Remediation: "Keep the minimum size at two or more (node pool minimum across all zones, target_size or autoscaler min_replicas); for an instance group, also use google_compute_region_instance_group_manager instead of a zonal group",
			References: []string{
				docsBase + "compute_region_instance_group_manager",
				docsBase + "compute_region_autoscaler",
				docsBase + "container_node_pool",
				"https://cloud.google.com/compute/docs/instance-groups/regional-migs",
			},
		},
		Fn: checkGCP008,
	})
}

func checkGCP008(r rules.Resource, all rules.Index) rules.Result {
	switch r.Type {
	case zonalMIG:
		// A zonal group fails at any size: zone is a required argument and
		// every instance is created in it.
		// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_instance_group_manager#zone-1
		return rules.Failed("Managed instance group is zonal: every instance is in one zone. A zone outage removes all of them at once.")
	case regionalMIG:
		return checkRegionalMIG(r, all)
	case gkeNodePool:
		return checkNodePool(r, all)
	}
	return rules.Skipped("resource type is not covered by this rule")
}

func instances(n int) string {
	if n == 1 {
		return "1 instance"
	}
	return strconv.Itoa(n) + " instances"
}

func nodes(n int) string {
	if n == 1 {
		return "1 node"
	}
	return strconv.Itoa(n) + " nodes"
}

func checkRegionalMIG(r rules.Resource, all rules.Index) rules.Result {
	scalers, certain := autoscalersFor(r, all)

	// An autoscaler decides the size; target_size is then usually omitted.
	lowest, autoscaled := 0, false
	for _, a := range scalers {
		const policy = "autoscaling_policy."
		mode, known, present := rules.GetString(a, policy+"mode")
		if !known {
			return rules.Skipped("%smode of autoscaler %s is unknown until apply", policy, a.Address)
		}
		// An autoscaler that is switched off does not change the group.
		if present && mode == "OFF" {
			continue
		}
		min, known, present := rules.GetInt(a, policy+"min_replicas")
		if !known {
			return rules.Skipped("%smin_replicas of autoscaler %s is unknown until apply", policy, a.Address)
		}
		// Absent: min_replicas is required, so there is no default to apply.
		// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_region_autoscaler#min_replicas-1
		if !present {
			return rules.Skipped("%smin_replicas of autoscaler %s is not set", policy, a.Address)
		}
		if !autoscaled || min < lowest {
			lowest = min
		}
		autoscaled = true
	}
	if autoscaled {
		if lowest < 2 {
			return rules.Failed("Regional managed instance group can be scaled in to %s by its autoscaler (min_replicas = %d). One instance failure then leaves no capacity.", instances(lowest), lowest)
		}
		return rules.Passed()
	}
	if !certain {
		return rules.Skipped("cannot tell from the plan whether an autoscaler targets this group")
	}

	size, known, present := rules.GetInt(r, "target_size")
	if !known {
		return rules.SkippedUnknown("target_size")
	}
	// Absent: "Defaults to 0".
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_region_instance_group_manager#target_size-1
	if !present {
		size = 0
	}
	if size < 2 {
		return rules.Failed("Regional managed instance group has a fixed size of %s (target_size = %d) and no autoscaler. One instance failure leaves no capacity.", instances(size), size)
	}
	return rules.Passed()
}

// autoscalersFor returns the regional autoscalers whose target is r. certain
// is false when some autoscaler in the plan has a target that cannot be
// followed, so it may or may not be this group.
func autoscalersFor(r rules.Resource, all rules.Index) (scalers []rules.Resource, certain bool) {
	certain = true
	for _, a := range all.ByType(regionScaler) {
		if len(a.Refs["target"]) > 0 {
			found, ok := all.Related(a, "target", regionalMIG)
			hit := false
			for _, f := range found {
				if f.Address == r.Address {
					hit = true
				}
			}
			switch {
			case hit:
				scalers = append(scalers, a)
			case !ok:
				certain = false
			}
			continue
		}

		// No reference in the configuration: a literal name or URL, or state
		// input.
		target, known, present := rules.GetString(a, "target")
		if !known {
			certain = false
			continue
		}
		if !present || target == "" {
			continue
		}
		matched, comparable := false, false
		for _, attr := range []string{"id", "self_link", "name"} {
			v, known, present := rules.GetString(r, attr)
			if !known || !present || v == "" {
				continue
			}
			comparable = true
			if target == v || strings.HasSuffix(target, "/"+v) {
				matched = true
			}
		}
		switch {
		case matched:
			scalers = append(scalers, a)
		case !comparable:
			certain = false
		}
	}
	return scalers, certain
}

func checkNodePool(r rules.Resource, all rules.Index) rules.Result {
	const block = "autoscaling."
	autoscaled, known := rules.HasBlock(r, "autoscaling")
	if !known {
		return rules.SkippedUnknown("autoscaling")
	}

	var (
		perZone int
		attr    string
	)
	if autoscaled {
		totalMin, minKnown, minPresent := rules.GetInt(r, block+"total_min_node_count")
		totalMax, maxKnown, maxPresent := rules.GetInt(r, block+"total_max_node_count")
		if !minKnown {
			return rules.SkippedUnknown(block + "total_min_node_count")
		}
		if !maxKnown {
			return rules.SkippedUnknown(block + "total_max_node_count")
		}
		// Total limits and per zone limits cannot be mixed, and an unset
		// limit is null in a plan and 0 in state. Total limits are in use
		// when either of them is above zero.
		// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_node_pool#total_min_node_count-1
		if (minPresent && totalMin > 0) || (maxPresent && totalMax > 0) {
			// Absent: no minimum, so the pool can scale in to zero.
			if !minPresent {
				totalMin = 0
			}
			if totalMin < 2 {
				return rules.Failed("Node pool can be scaled in to %s in total (%stotal_min_node_count = %d). When that node fails or is upgraded, its workloads have nowhere to run.", nodes(totalMin), block, totalMin)
			}
			return rules.Passed()
		}

		min, known, present := rules.GetInt(r, block+"min_node_count")
		if !known {
			return rules.SkippedUnknown(block + "min_node_count")
		}
		// Absent: no minimum, so the pool can scale in to zero ("Must be
		// >=0").
		// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_node_pool#min_node_count-1
		if !present {
			min = 0
		}
		perZone, attr = min, block+"min_node_count"
	} else {
		count, known, present := rules.GetInt(r, "node_count")
		if !known {
			return rules.SkippedUnknown("node_count")
		}
		attr = "node_count"
		if !present {
			// Absent: the docs give no default for node_count; the pool is
			// then created with initial_node_count nodes per zone.
			// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_node_pool#initial_node_count-1
			count, known, present = rules.GetInt(r, "initial_node_count")
			if !known {
				return rules.SkippedUnknown("initial_node_count")
			}
			if !present {
				return rules.Skipped("neither node_count nor initial_node_count is set, so the size of the pool is not in the plan")
			}
			attr = "initial_node_count"
		}
		perZone = count
	}

	// node_count and autoscaling.min_node_count are per zone. Zero is zero
	// and two or more is enough in any number of zones; only a value of one
	// needs the zone count.
	zones := 1
	if perZone == 1 {
		n, why := nodePoolZones(r, all)
		if why != "" {
			return rules.Skipped("%s", why)
		}
		zones = n
	}
	total := perZone * zones
	if total >= 2 {
		return rules.Passed()
	}
	zoneText := "in its only zone"
	if perZone == 0 {
		zoneText = "per zone"
	}
	if autoscaled {
		return rules.Failed("Node pool can be scaled in to %s in total (%s = %d %s). When that node fails or is upgraded, its workloads have nowhere to run.", nodes(total), attr, perZone, zoneText)
	}
	return rules.Failed("Node pool has a fixed size of %s in total (%s = %d %s). When that node fails or is upgraded, its workloads have nowhere to run.", nodes(total), attr, perZone, zoneText)
}

// nodePoolZones returns the number of zones a node pool spans, or a lower
// bound of two for a regional cluster that does not list its zones. why is
// set when the number cannot be determined.
func nodePoolZones(r rules.Resource, all rules.Index) (zones int, why string) {
	// node_locations is computed when omitted ("If unspecified, the
	// cluster-level node_locations will be used"), so an unknown value with
	// no expression behind it means the argument was left out.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_node_pool#node_locations-1
	own, known, _ := rules.GetStrings(r, "node_locations")
	if !known && len(r.Refs["node_locations"]) > 0 {
		return 0, "node_locations is unknown until apply"
	}
	if known && len(own) > 0 {
		return distinct(own), ""
	}

	cluster, ok := nodePoolCluster(r, all)
	if !ok {
		return 0, "the cluster of this node pool cannot be resolved from the plan, so the number of zones is not known"
	}
	location, known, present := rules.GetString(cluster, "location")
	if !known || !present || location == "" {
		return 0, "location of cluster " + cluster.Address + " is not known, so the number of zones is not known"
	}
	extra, known, _ := rules.GetStrings(cluster, "node_locations")
	if !known && len(cluster.Refs["node_locations"]) > 0 {
		return 0, "node_locations of cluster " + cluster.Address + " is unknown until apply"
	}
	if !known {
		extra = nil
	}
	if isZone(location) {
		// A zonal cluster runs nodes in its own zone plus node_locations.
		// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_cluster#node_locations-1
		return distinct(append([]string{location}, extra...)), ""
	}
	if len(extra) > 0 {
		return distinct(extra), ""
	}
	// A regional cluster without node_locations has "default node locations
	// in those zones" of the region. The plan does not say how many, but a
	// region has more than one zone, so two is a safe lower bound.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_cluster#location-1
	return 2, ""
}

// nodePoolCluster follows the pool's cluster argument to the cluster in the
// plan.
func nodePoolCluster(r rules.Resource, all rules.Index) (rules.Resource, bool) {
	if found, ok := all.Related(r, "cluster", gkeCluster); ok && len(found) == 1 {
		return found[0], true
	}
	if len(r.Refs["cluster"]) > 0 {
		return rules.Resource{}, false
	}
	// A literal cluster name: accept it when exactly one cluster in the plan
	// has that name.
	name, known, present := rules.GetString(r, "cluster")
	if !known || !present || name == "" {
		return rules.Resource{}, false
	}
	var match []rules.Resource
	for _, c := range all.ByType(gkeCluster) {
		cn, known, present := rules.GetString(c, "name")
		if !known {
			return rules.Resource{}, false
		}
		if present && cn == name {
			match = append(match, c)
		}
	}
	if len(match) != 1 {
		return rules.Resource{}, false
	}
	return match[0], true
}

func distinct(s []string) int {
	seen := map[string]bool{}
	for _, v := range s {
		seen[v] = true
	}
	return len(seen)
}
