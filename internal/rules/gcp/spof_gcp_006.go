package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-006",
			Title:       "Memorystore for Redis instance has no replica",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "google",
			Resources:   []string{redisInstance},
			Rationale:   "A Basic tier Redis instance is a single node with no replica and no failover. A node failure, a zone outage or routine maintenance makes it unavailable and empties it.",
			Remediation: `Set tier = "STANDARD_HA"`,
			References: []string{
				docsBase + "redis_instance#tier-1",
				"https://cloud.google.com/memorystore/docs/redis/high-availability-for-memorystore-for-redis",
			},
		},
		Fn: checkGCP006,
	})
}

func checkGCP006(r rules.Resource, _ rules.Index) rules.Result {
	tier, known, present := rules.GetString(r, "tier")
	if !known {
		return rules.SkippedUnknown("tier")
	}
	// Absent: "Default value is BASIC", a standalone instance.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/redis_instance#tier-1
	if !present || tier == "BASIC" {
		return rules.Failed("Redis instance is Basic tier: a single node with no replica. A node failure or a zone outage takes the cache down and loses its contents.")
	}
	if tier != "STANDARD_HA" {
		return rules.Skipped("tier is not a value this rule recognises")
	}
	return rules.Passed()
}
