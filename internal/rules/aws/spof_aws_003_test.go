package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS003(t *testing.T) {
	const db, cluster = "aws_db_instance.main", "aws_rds_cluster.main"
	runCases(t, checkAWS003, []ruleCase{
		{name: "fail: both problems, one message", r: res(db, vals{"deletion_protection": false, "skip_final_snapshot": true}, nil), want: rules.Fail, msg: "deletion protection is off and the final snapshot is skipped"},
		{name: "fail: protection absent, default is off", r: res(db, nil, nil), want: rules.Fail, msg: "deletion protection is off."},
		{name: "fail: only the snapshot is skipped", r: res(cluster, vals{"deletion_protection": true, "skip_final_snapshot": true}, nil), want: rules.Fail, msg: "RDS cluster: the final snapshot is skipped."},
		{name: "pass: protected, snapshot absent defaults to taken", r: res(cluster, vals{"deletion_protection": true}, nil), want: rules.Pass},
		{name: "pass: protected and snapshot kept", r: res(db, vals{"deletion_protection": true, "skip_final_snapshot": false}, nil), want: rules.Pass},
		{name: "skip: protection unknown, snapshot fine", r: unknown(res(db, vals{"skip_final_snapshot": false}, nil), "deletion_protection"), want: rules.Skip, msg: "deletion_protection"},
		{name: "fail: known problem wins over unknown", r: unknown(res(db, vals{"deletion_protection": false}, nil), "skip_final_snapshot"), want: rules.Fail, msg: "deletion protection is off."},
		{name: "pass: protected replica may skip the final snapshot", r: res(db, vals{"replicate_source_db": "orders", "deletion_protection": true, "skip_final_snapshot": true}, nil), want: rules.Pass},
		{name: "fail: unprotected replica", r: res(db, vals{"replicate_source_db": "orders", "skip_final_snapshot": true}, nil), want: rules.Fail, msg: "deletion protection is off."},
	})
}
