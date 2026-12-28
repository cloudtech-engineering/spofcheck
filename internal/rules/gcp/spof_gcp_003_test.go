package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func sqlVersion(version string, settings m) m {
	return m{"database_version": version, "settings": block(settings)}
}

func TestGCP003(t *testing.T) {
	on := m{"enabled": true}
	with := func(extra m) m {
		out := m{"enabled": true}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	runCases(t, checkGCP003, plan.NewIndex(nil), []ruleCase{
		{name: "fail: postgres, PITR false", r: plan.Resource{Values: sqlVersion("POSTGRES_15", m{"backup_configuration": block(with(m{"point_in_time_recovery_enabled": false}))})}, want: rules.Fail},
		{name: "fail: sql server, PITR false", r: plan.Resource{Values: sqlVersion("SQLSERVER_2022_STANDARD", m{"backup_configuration": block(with(m{"point_in_time_recovery_enabled": false}))})}, want: rules.Fail},
		{name: "fail: mysql, binary log false", r: plan.Resource{Values: sqlVersion("MYSQL_8_0", m{"backup_configuration": block(with(m{"binary_log_enabled": false}))})}, want: rules.Fail, msg: "binary logging"},
		{name: "fail: mysql, binary log absent, default is off", r: plan.Resource{Values: sqlVersion("MYSQL_8_0", m{"backup_configuration": block(on)})}, want: rules.Fail},
		{name: "fail: mysql ignores point_in_time_recovery_enabled", r: plan.Resource{Values: sqlVersion("MYSQL_8_4", m{"backup_configuration": block(with(m{"point_in_time_recovery_enabled": true, "binary_log_enabled": false}))})}, want: rules.Fail},
		{name: "fail: postgres, PITR absent, edition ENTERPRISE", r: plan.Resource{Values: sqlVersion("POSTGRES_15", m{"edition": "ENTERPRISE", "backup_configuration": block(on)})}, want: rules.Fail},
		{name: "skip: postgres, PITR absent, edition not set", r: plan.Resource{Values: sqlVersion("POSTGRES_17", m{"backup_configuration": block(on)})}, want: rules.Skip, msg: "edition"},
		{name: "skip: postgres, PITR absent, edition ENTERPRISE_PLUS", r: plan.Resource{Values: sqlVersion("POSTGRES_17", m{"edition": "ENTERPRISE_PLUS", "backup_configuration": block(on)})}, want: rules.Skip},
		{name: "pass: postgres, PITR true", r: plan.Resource{Values: sqlVersion("POSTGRES_15", m{"backup_configuration": block(with(m{"point_in_time_recovery_enabled": true}))})}, want: rules.Pass},
		{name: "pass: mysql, binary log true", r: plan.Resource{Values: sqlVersion("MYSQL_8_0", m{"backup_configuration": block(with(m{"binary_log_enabled": true}))})}, want: rules.Pass},
		{name: "skip: PITR omitted and computed", r: plan.Resource{
			Values:  sqlVersion("POSTGRES_15", m{"backup_configuration": block(on)}),
			Unknown: m{"settings": block(m{"backup_configuration": block(m{"point_in_time_recovery_enabled": true})})},
		}, want: rules.Skip, msg: "point_in_time_recovery_enabled"},
		{name: "skip: binary log omitted and computed", r: plan.Resource{
			Values:  sqlVersion("MYSQL_8_0", m{"backup_configuration": block(on)}),
			Unknown: m{"settings": block(m{"backup_configuration": block(m{"binary_log_enabled": true})})},
		}, want: rules.Skip, msg: "binary_log_enabled"},
		{name: "skip: backups off, reported by 002", r: plan.Resource{Values: sqlVersion("POSTGRES_15", m{"backup_configuration": block(m{"enabled": false, "point_in_time_recovery_enabled": false})})}, want: rules.Skip, msg: "SPOF-GCP-002"},
		{name: "skip: backup block unknown", r: plan.Resource{
			Values:  sqlVersion("POSTGRES_15", m{}),
			Unknown: m{"settings": block(m{"backup_configuration": true})},
		}, want: rules.Skip},
		{name: "skip: database_version unknown", r: plan.Resource{
			Values:  m{"settings": block(m{"backup_configuration": block(on)})},
			Unknown: m{"database_version": true},
		}, want: rules.Skip, msg: "database_version"},
		{name: "skip: unrecognised database_version", r: plan.Resource{Values: sqlVersion("ORACLE_19", m{"backup_configuration": block(on)})}, want: rules.Skip},
		{name: "skip: read replica", r: plan.Resource{Values: m{
			"master_instance_name": "orders",
			"database_version":     "POSTGRES_15",
			"settings":             block(m{"backup_configuration": block(with(m{"point_in_time_recovery_enabled": false}))}),
		}}, want: rules.Skip},
	})
}
