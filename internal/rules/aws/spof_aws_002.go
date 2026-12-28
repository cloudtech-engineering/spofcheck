package aws

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-002",
			Title:       "RDS automated backups are disabled",
			Category:    rules.DataProtection,
			Severity:    rules.High,
			Provider:    "aws",
			Resources:   []string{"aws_db_instance", "aws_rds_cluster"},
			Rationale:   "With a backup retention period of 0, RDS takes no automated backups and point-in-time restore is not available. After a bad migration or an accidental delete of data there is nothing to restore from.",
			Remediation: "Set backup_retention_period to 7 or more",
			References: []string{
				docs + "db_instance#backup_retention_period-1",
				docs + "rds_cluster#backup_retention_period-1",
				"https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_WorkingWithAutomatedBackups.html",
			},
		},
		Fn: checkAWS002,
	})
}

func checkAWS002(r rules.Resource, _ rules.Index) rules.Result {
	isInstance := r.Type == "aws_db_instance"
	if isInstance {
		// A read replica is rebuilt from its source, which is the instance
		// whose backups matter.
		if replica, unknown := isDBReplica(r); unknown != "" {
			return rules.SkippedUnknown(unknown)
		} else if replica {
			return rules.Skipped("read replica; backups are checked on the source instance")
		}
	}

	days, known, present := rules.GetInt(r, "backup_retention_period")
	if !known {
		return rules.SkippedUnknown("backup_retention_period")
	}
	if !present {
		if isInstance {
			// Absent: "Default is 0", which turns automated backups off.
			// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance#backup_retention_period-1
			return rules.Failed("RDS instance has no automated backups (backup_retention_period defaults to 0). Data cannot be restored to an earlier point in time.")
		}
		// Absent: "Default 1", so a cluster keeps one day of backups.
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster#backup_retention_period-1
		return rules.Passed()
	}
	if days <= 0 {
		what := "RDS cluster"
		if isInstance {
			what = "RDS instance"
		}
		return rules.Failed("%s has no automated backups (backup_retention_period = 0). Data cannot be restored to an earlier point in time.", what)
	}
	return rules.Passed()
}
