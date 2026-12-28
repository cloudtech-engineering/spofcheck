package aws

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-001",
			Title:       "RDS instance is not Multi-AZ",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "aws",
			Resources:   []string{"aws_db_instance"},
			Rationale:   "A single-AZ RDS instance runs in one availability zone with no standby. A zone outage, or a failure of the underlying host, takes the database down until AWS recovers it.",
			Remediation: "Set multi_az = true",
			References: []string{
				docs + "db_instance#multi_az-1",
				"https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/Concepts.MultiAZ.html",
			},
		},
		Fn: checkAWS001,
	})
}

func checkAWS001(r rules.Resource, _ rules.Index) rules.Result {
	// A read replica is not the primary copy of the data; its availability is
	// a different question from the one this rule asks.
	//
	// aws_db_instance has no cluster_identifier argument: Aurora instances
	// are aws_rds_cluster_instance resources and are covered by SPOF-AWS-004,
	// so there is no cluster member case to skip here.
	if replica, unknown := isDBReplica(r); unknown != "" {
		return rules.SkippedUnknown(unknown)
	} else if replica {
		return rules.Skipped("read replica; the rule checks primary instances")
	}

	multiAZ, known, present := rules.GetBool(r, "multi_az")
	if !known {
		// multi_az is computed when omitted, so on a new instance it is
		// "unknown until apply" even though nobody set it. RDS creates a
		// single-AZ instance unless Multi-AZ is requested (CreateDBInstance,
		// MultiAZ), so an argument the configuration never mentions is a
		// known answer, not an unknown one.
		if rules.OmittedInConfig(r, "multi_az") {
			return rules.Failed("RDS instance is not Multi-AZ (multi_az is not set). An availability zone outage takes the database down.")
		}
		return rules.SkippedUnknown("multi_az")
	}
	// Absent: the provider leaves Multi-AZ off unless it is requested.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance#multi_az-1
	if !present || !multiAZ {
		return rules.Failed("RDS instance is not Multi-AZ. An availability zone outage takes the database down.")
	}
	return rules.Passed()
}
