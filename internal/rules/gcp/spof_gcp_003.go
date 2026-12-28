package gcp

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-003",
			Title:       "Cloud SQL instance has no point-in-time recovery",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{sqlInstance},
			Rationale:   "With backups but no point-in-time recovery, a restore goes back to the last backup, which can be up to a day old. Everything written since then is lost.",
			Remediation: "Set point_in_time_recovery_enabled = true (PostgreSQL, SQL Server) or binary_log_enabled = true (MySQL) in the backup_configuration block",
			References: []string{
				docsBase + "sql_database_instance#point_in_time_recovery_enabled-1",
				"https://cloud.google.com/sql/docs/postgres/backup-recovery/pitr",
			},
		},
		Fn: checkGCP003,
	})
}

func checkGCP003(r rules.Resource, _ rules.Index) rules.Result {
	if res, skip := sqlReadReplica(r); skip {
		return res
	}

	// Point-in-time recovery needs backups. When they are off, SPOF-GCP-002
	// reports it; a second finding for the same cause would be noise, and a
	// pass would be untrue.
	enabled, known := sqlBackupsEnabled(r)
	if !known {
		return rules.SkippedUnknown("settings.backup_configuration.enabled")
	}
	if !enabled {
		return rules.Skipped("automated backups are not enabled, see SPOF-GCP-002")
	}

	version, known, present := rules.GetString(r, "database_version")
	if !known {
		return rules.SkippedUnknown("database_version")
	}
	if !present {
		return rules.Skipped("database_version is not set")
	}

	const block = "settings.backup_configuration."
	switch {
	case strings.HasPrefix(version, "MYSQL_"):
		on, known, present := rules.GetBool(r, block+"binary_log_enabled")
		if !known {
			return rules.SkippedUnknown(block + "binary_log_enabled")
		}
		// Absent: binary logging is on only when binary_log_enabled is true.
		// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance#binary_log_enabled-1
		if !present || !on {
			return rules.Failed("Cloud SQL for MySQL instance has backups but no binary logging, so point-in-time recovery is not possible. A restore loses everything written since the last backup.")
		}
		return rules.Passed()

	case strings.HasPrefix(version, "POSTGRES_"), strings.HasPrefix(version, "SQLSERVER_"):
		on, known, present := rules.GetBool(r, block+"point_in_time_recovery_enabled")
		if !known {
			return rules.SkippedUnknown(block + "point_in_time_recovery_enabled")
		}
		if !present {
			// Absent: the default depends on the edition. "Enabled by default
			// for PostgreSQL Enterprise Plus and SQL Server Enterprise Plus
			// instances", and the edition itself defaults by database version
			// when it is not set. Only the Enterprise edition is known to
			// leave it off.
			// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance#point_in_time_recovery_enabled-1
			// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance#edition-1
			edition, known, present := rules.GetString(r, "settings.edition")
			if !known {
				return rules.SkippedUnknown("settings.edition")
			}
			if !present || edition != "ENTERPRISE" {
				return rules.Skipped("point_in_time_recovery_enabled is not set and its default depends on the edition")
			}
		}
		if !on {
			return rules.Failed("Cloud SQL instance has backups but point-in-time recovery is off. A restore loses everything written since the last backup.")
		}
		return rules.Passed()
	}
	return rules.Skipped("database_version is not a MySQL, PostgreSQL or SQL Server version this rule recognises")
}
