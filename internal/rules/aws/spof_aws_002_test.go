package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS002(t *testing.T) {
	const db, cluster = "aws_db_instance.main", "aws_rds_cluster.main"
	runCases(t, checkAWS002, []ruleCase{
		{name: "fail: instance retention 0", r: res(db, vals{"backup_retention_period": float64(0)}, nil), want: rules.Fail, msg: "RDS instance"},
		{name: "fail: instance retention absent, default is 0", r: res(db, nil, nil), want: rules.Fail, msg: "defaults to 0"},
		{name: "pass: instance retention 7", r: res(db, vals{"backup_retention_period": float64(7)}, nil), want: rules.Pass},
		{name: "skip: instance retention unknown", r: unknown(res(db, nil, nil), "backup_retention_period"), want: rules.Skip, msg: "backup_retention_period"},
		{name: "skip: instance is a read replica", r: res(db, vals{"replicate_source_db": "orders", "backup_retention_period": float64(0)}, nil), want: rules.Skip},
		{name: "fail: cluster retention 0", r: res(cluster, vals{"backup_retention_period": float64(0)}, nil), want: rules.Fail, msg: "RDS cluster"},
		{name: "pass: cluster retention absent, default is 1", r: res(cluster, nil, nil), want: rules.Pass},
		{name: "pass: cluster retention 14", r: res(cluster, vals{"backup_retention_period": float64(14)}, nil), want: rules.Pass},
		{name: "skip: cluster retention unknown", r: unknown(res(cluster, nil, nil), "backup_retention_period"), want: rules.Skip},
	})
}
