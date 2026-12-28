package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-005",
			Title:       "GKE cluster is zonal",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "google",
			Resources:   []string{gkeCluster},
			Rationale:   "A zonal GKE cluster has a single control plane in one zone. When that zone is down, or during a control plane upgrade, the Kubernetes API is unavailable: nothing can be deployed, scaled or rescheduled.",
			Remediation: "Set location to a region (for example europe-west1) instead of a zone; this replaces the cluster",
			References: []string{
				docsBase + "container_cluster#location-1",
				"https://cloud.google.com/kubernetes-engine/docs/concepts/regional-clusters",
			},
		},
		Fn: checkGCP005,
	})
}

func checkGCP005(r rules.Resource, _ rules.Index) rules.Result {
	location, known, present := rules.GetString(r, "location")
	if !known {
		return rules.SkippedUnknown("location")
	}
	// Absent: there is no documented default. The provider falls back to its
	// own region or zone setting, which the plan does not show.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_cluster#location-1
	if !present || location == "" {
		return rules.Skipped("location is not set on the cluster, so it comes from the provider configuration")
	}
	if !isZone(location) {
		return rules.Passed()
	}

	// "In a multi-zonal cluster, the cluster master is only present in a
	// single zone while nodes are present in each of the primary zone and the
	// node locations."
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/container_cluster#node_locations-1
	extra, known, _ := rules.GetStrings(r, "node_locations")
	if known && len(extra) > 0 {
		return rules.Failed("GKE cluster is multi-zonal: the nodes are spread over several zones, but the control plane is still in the single zone %s. An outage of that zone makes the Kubernetes API unavailable.", location)
	}
	return rules.Failed("GKE cluster is zonal: the control plane and, by default, the nodes are in the single zone %s. An outage of that zone takes the cluster down.", location)
}
