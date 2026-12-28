package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-001",
			Title:       "Cloud SQL instance is not highly available",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "google",
			Resources:   []string{sqlInstance},
			Rationale:   "A zonal Cloud SQL instance runs in one zone with no standby. A zone outage, or a failure of the underlying host, takes the database down until Google recovers it.",
			Remediation: `Set availability_type = "REGIONAL" in the settings block`,
			References: []string{
				docsBase + "sql_database_instance#availability_type-1",
				"https://cloud.google.com/sql/docs/postgres/high-availability",
			},
		},
		Fn: checkGCP001,
	})
}

func checkGCP001(r rules.Resource, _ rules.Index) rules.Result {
	if res, skip := sqlReadReplica(r); skip {
		return res
	}

	typ, known, present := rules.GetString(r, "settings.availability_type")
	if !known {
		return rules.SkippedUnknown("settings.availability_type")
	}
	// Absent: "Defaults to ZONAL".
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance#availability_type-1
	if !present || typ != "REGIONAL" {
		return rules.Failed("Cloud SQL instance is zonal, with no standby in another zone. A zone outage takes the database down.")
	}
	return rules.Passed()
}
