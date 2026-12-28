package aws

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-005",
			Title:       "ElastiCache replication group has no automatic Multi-AZ failover",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "aws",
			Resources:   []string{"aws_elasticache_replication_group"},
			Rationale:   "Without automatic failover, the loss of the primary node leaves the cache read-only or down until someone promotes a replica by hand. Without Multi-AZ, primary and replicas can sit in the same availability zone and fail together.",
			Remediation: "Set automatic_failover_enabled = true and multi_az_enabled = true, with at least two cache clusters",
			References: []string{
				docs + "elasticache_replication_group#automatic_failover_enabled-1",
				docs + "elasticache_replication_group#multi_az_enabled-1",
				"https://docs.aws.amazon.com/AmazonElastiCache/latest/dg/AutoFailover.html",
			},
		},
		Fn: checkAWS005,
	})
}

func checkAWS005(r rules.Resource, _ rules.Index) rules.Result {
	// A secondary group of a global datastore takes its topology from the
	// global group. global_replication_group_id is computed when omitted, so
	// only a known value says anything; unknown means "not configured here".
	if id, known, present := rules.GetString(r, "global_replication_group_id"); known && present && id != "" {
		return rules.Skipped("member of a global replication group; failover is governed by the global datastore")
	}

	var problems, unknown []string

	failover, known, present := rules.GetBool(r, "automatic_failover_enabled")
	switch {
	case !known:
		unknown = append(unknown, "automatic_failover_enabled")
	// Absent: "Defaults to false".
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/elasticache_replication_group#automatic_failover_enabled-1
	case !present || !failover:
		problems = append(problems, "automatic failover is off")
	}

	multiAZ, known, present := rules.GetBool(r, "multi_az_enabled")
	switch {
	case !known:
		unknown = append(unknown, "multi_az_enabled")
	// Absent: the argument is optional and the provider schema defaults it
	// to false; the documentation states no other default.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/elasticache_replication_group#multi_az_enabled-1
	case !present || !multiAZ:
		problems = append(problems, "Multi-AZ is off")
	}

	switch {
	case len(problems) == 2:
		return rules.Failed("ElastiCache replication group: automatic failover is off and Multi-AZ is off. If the primary node or its zone fails, the cache stays down until a replica is promoted by hand.")
	case len(problems) == 1 && problems[0] == "automatic failover is off":
		return rules.Failed("ElastiCache replication group: automatic failover is off. If the primary node fails, the cache stays down until a replica is promoted by hand.")
	case len(problems) == 1:
		return rules.Failed("ElastiCache replication group: Multi-AZ is off. Primary and replicas can share one availability zone and fail together.")
	case len(unknown) > 0:
		return rules.SkippedUnknown(strings.Join(unknown, ", "))
	}
	return rules.Passed()
}
