package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-004",
			Title:       "Cloud SQL instance can be destroyed by Terraform",
			Category:    rules.ChangeSafety,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{sqlInstance},
			Rationale:   "With deletion protection turned off, a mistaken terraform destroy, or a change that forces replacement, deletes the instance and its databases.",
			Remediation: "Set deletion_protection = true, or remove the line",
			References: []string{
				docsBase + "sql_database_instance#deletion_protection-1",
				"https://cloud.google.com/sql/docs/postgres/deletion-protection",
			},
		},
		Fn: checkGCP004,
	})
}

func checkGCP004(r rules.Resource, _ rules.Index) rules.Result {
	protected, known, present := rules.GetBool(r, "deletion_protection")
	if !known {
		return rules.SkippedUnknown("deletion_protection")
	}
	// Absent: protected. "When the field is set to true or unset in Terraform
	// state, a terraform apply or terraform destroy that would delete the
	// instance will fail."
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance#deletion_protection-1
	if present && !protected {
		return rules.Failed("Cloud SQL instance has deletion_protection set to false. One terraform destroy or forced replacement deletes it.")
	}
	return rules.Passed()
}
