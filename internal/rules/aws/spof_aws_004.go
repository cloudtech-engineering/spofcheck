package aws

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-004",
			Title:       "Aurora cluster has a single instance",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "aws",
			Resources:   []string{"aws_rds_cluster"},
			Rationale:   "An Aurora cluster with one instance has no reader to promote. When that instance or its availability zone fails, the database is down until Aurora has created a replacement, which takes minutes.",
			Remediation: "Add a second aws_rds_cluster_instance for the cluster, in another availability zone",
			References: []string{
				docs + "rds_cluster",
				docs + "rds_cluster_instance#cluster_identifier-1",
				"https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/Concepts.AuroraHighAvailability.html",
			},
		},
		Fn: checkAWS004,
	})
}

func checkAWS004(r rules.Resource, all rules.Index) rules.Result {
	mode, known, present := rules.GetString(r, "engine_mode")
	if !known {
		return rules.SkippedUnknown("engine_mode")
	}
	// Absent: "Defaults to: provisioned", which is checked. Serverless v2
	// also runs as provisioned and has cluster instances.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster#engine_mode-1
	if present && mode == "serverless" {
		return rules.Skipped("Aurora Serverless v1 cluster; it has no cluster instances")
	}

	// A Multi-AZ DB cluster (engine mysql or postgres, sized through
	// db_cluster_instance_class) gets one writer and two readers from RDS and
	// has no aws_rds_cluster_instance resources.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster#rds-multi-az-cluster
	engine, known, present := rules.GetString(r, "engine")
	if !known {
		return rules.SkippedUnknown("engine")
	}
	if present && (engine == "mysql" || engine == "postgres") {
		return rules.Skipped("Multi-AZ DB cluster; RDS manages its three instances")
	}
	if class, known, present := rules.GetString(r, "db_cluster_instance_class"); !known {
		return rules.SkippedUnknown("db_cluster_instance_class")
	} else if present && class != "" {
		return rules.Skipped("Multi-AZ DB cluster; RDS manages its three instances")
	}

	var members []string
	unresolved := ""
	for _, inst := range all.ByType("aws_rds_cluster_instance") {
		switch clusterMember(r, inst, all) {
		case memberYes:
			members = append(members, inst.Address)
		case memberUnknown:
			if unresolved == "" {
				unresolved = inst.Address
			}
		}
	}

	switch {
	case len(members) >= 2:
		return rules.Passed()
	case unresolved != "":
		return rules.Skipped("cannot tell which cluster %s belongs to", unresolved)
	case len(members) == 1:
		return rules.Failed("Aurora cluster has one instance (%s). If it fails, there is no reader to promote and the database is down until a replacement starts.", members[0])
	}
	// No instance in the plan points at this cluster. A cluster without
	// instances serves nothing, so the likelier explanation is that they are
	// managed in another configuration. That is not evidence of a risk.
	return rules.Skipped("no aws_rds_cluster_instance in this plan references the cluster; its instances may be managed elsewhere")
}

type membership int

const (
	memberNo membership = iota
	memberYes
	memberUnknown
)

// clusterMember decides whether inst belongs to cluster, through its
// cluster_identifier.
func clusterMember(cluster, inst rules.Resource, all rules.Index) membership {
	if len(inst.Refs["cluster_identifier"]) > 0 {
		found, ok := all.Related(inst, "cluster_identifier", "aws_rds_cluster")
		switch {
		case !ok:
			return memberUnknown
		case !containsAddr(found, cluster.Address):
			return memberNo
		case len(found) == 1:
			return memberYes
		}
		// The reference names a cluster resource with several instances
		// (count or for_each) and the plan does not say which one is meant.
		return memberUnknown
	}

	want, known, present := rules.GetString(inst, "cluster_identifier")
	if !known || !present {
		return memberUnknown
	}
	// A literal is compared with the cluster's id and with its name. Both are
	// the same string once the cluster exists.
	comparable := false
	for _, attr := range []string{"id", "cluster_identifier"} {
		have, known, present := rules.GetString(cluster, attr)
		if known && present {
			comparable = true
			if have == want {
				return memberYes
			}
		}
	}
	if !comparable {
		return memberUnknown
	}
	return memberNo
}
