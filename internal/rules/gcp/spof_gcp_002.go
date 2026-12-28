package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-002",
			Title:       "Cloud SQL instance has no automated backups",
			Category:    rules.DataProtection,
			Severity:    rules.High,
			Provider:    "google",
			Resources:   []string{sqlInstance},
			Rationale:   "Without automated backups there is nothing to restore from after a bad migration, an accidental delete or data corruption. The data is lost.",
			Remediation: "Add a backup_configuration block with enabled = true to the settings block",
			References: []string{
				docsBase + "sql_database_instance#enabled-1",
				"https://cloud.google.com/sql/docs/postgres/backup-recovery/backups",
			},
		},
		Fn: checkGCP002,
	})
}

func checkGCP002(r rules.Resource, _ rules.Index) rules.Result {
	if res, skip := sqlReadReplica(r); skip {
		return res
	}

	// The absent case and its default are handled in sqlBackupsEnabled.
	enabled, known := sqlBackupsEnabled(r)
	if !known {
		return rules.SkippedUnknown("settings.backup_configuration.enabled")
	}
	if !enabled {
		return rules.Failed("Cloud SQL instance has automated backups turned off. There is nothing to restore from if the data is damaged or deleted.")
	}
	return rules.Passed()
}
