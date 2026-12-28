package aws

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-003",
			Title:       "RDS database can be deleted without a safety net",
			Category:    rules.ChangeSafety,
			Severity:    rules.Medium,
			Provider:    "aws",
			Resources:   []string{"aws_db_instance", "aws_rds_cluster"},
			Rationale:   "Without deletion protection, a terraform destroy or a change that forces replacement deletes the database. If the final snapshot is skipped as well, the data is gone with it.",
			Remediation: "Set deletion_protection = true and skip_final_snapshot = false with a final_snapshot_identifier",
			References: []string{
				docs + "db_instance#deletion_protection-1",
				docs + "rds_cluster#deletion_protection-1",
				"https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_DeleteInstance.html",
			},
		},
		Fn: checkAWS003,
	})
}

func checkAWS003(r rules.Resource, _ rules.Index) rules.Result {
	var problems, unknown []string

	protected, known, present := rules.GetBool(r, "deletion_protection")
	switch {
	case !known:
		unknown = append(unknown, "deletion_protection")
	// Absent: "The default is false" on both resources.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance#deletion_protection-1
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster#deletion_protection-1
	case !present || !protected:
		problems = append(problems, "deletion protection is off")
	}

	// A read replica cannot take a final snapshot (final_snapshot_identifier
	// "must not be provided when deleting a read replica"), so skipping it
	// there is not a choice the owner made.
	checkSnapshot := true
	if r.Type == "aws_db_instance" {
		if replica, unknownAttr := isDBReplica(r); unknownAttr != "" {
			unknown = append(unknown, unknownAttr)
			checkSnapshot = false
		} else if replica {
			checkSnapshot = false
		}
	}
	if checkSnapshot {
		skip, known, present := rules.GetBool(r, "skip_final_snapshot")
		switch {
		case !known:
			unknown = append(unknown, "skip_final_snapshot")
		// Absent: "Default is false", so a final snapshot is taken.
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance#skip_final_snapshot-1
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster#skip_final_snapshot-1
		case present && skip:
			problems = append(problems, "the final snapshot is skipped")
		}
	}

	what := "RDS cluster"
	if r.Type == "aws_db_instance" {
		what = "RDS instance"
	}
	switch {
	case len(problems) == 2:
		return rules.Failed("%s: %s. A destroy or a forced replacement deletes the database and leaves no snapshot.", what, joinAnd(problems))
	case len(problems) == 1 && problems[0] == "deletion protection is off":
		return rules.Failed("%s: deletion protection is off. A destroy or a forced replacement deletes the database.", what)
	case len(problems) == 1:
		return rules.Failed("%s: the final snapshot is skipped. If the database is deleted, no snapshot of its data is kept.", what)
	case len(unknown) > 0:
		return rules.SkippedUnknown(strings.Join(unknown, ", "))
	}
	return rules.Passed()
}
