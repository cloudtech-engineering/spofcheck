package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS001(t *testing.T) {
	const db = "aws_db_instance.main"
	runCases(t, checkAWS001, []ruleCase{
		{name: "fail: multi_az false", r: res(db, vals{"multi_az": false}, nil), want: rules.Fail},
		{name: "fail: multi_az absent, default is off", r: res(db, nil, nil), want: rules.Fail},
		{name: "pass: multi_az true", r: res(db, vals{"multi_az": true}, nil), want: rules.Pass},
		{name: "skip: multi_az unknown", r: unknown(res(db, nil, nil), "multi_az"), want: rules.Skip, msg: "multi_az"},
		{name: "skip: read replica", r: res(db, vals{"replicate_source_db": "orders", "multi_az": false}, nil), want: rules.Skip},
		{name: "skip: replica of a Multi-AZ DB cluster", r: res(db, vals{"replicate_source_db_cluster": "orders", "multi_az": false}, nil), want: rules.Skip},
		{name: "skip: replicate_source_db unknown", r: unknown(res(db, vals{"multi_az": false}, nil), "replicate_source_db"), want: rules.Skip, msg: "replicate_source_db"},
		{name: "skip: replica whose source is known after apply", r: unknown(res(db, vals{"multi_az": false}, refs{"replicate_source_db": {"aws_db_instance.orders"}}), "replicate_source_db"), want: rules.Skip, msg: "read replica"},
		{name: "fail: empty replicate_source_db is not a replica", r: res(db, vals{"replicate_source_db": "", "multi_az": false}, nil), want: rules.Fail},
	})
}

// On a new instance multi_az is unknown until apply whether or not anybody
// wrote it. The configuration tells the two cases apart.
func TestAWS001OmittedInConfiguration(t *testing.T) {
	const db = "aws_db_instance.main"
	omitted := unknown(res(db, nil, nil), "multi_az")
	omitted.Configured = map[string]bool{"engine": true}
	fromVariable := unknown(res(db, nil, nil), "multi_az")
	fromVariable.Configured = map[string]bool{"engine": true, "multi_az": true}
	runCases(t, checkAWS001, []ruleCase{
		{name: "fail: multi_az never written, RDS default is single-AZ", r: omitted, want: rules.Fail, msg: "not set"},
		{name: "skip: multi_az written but only known after apply", r: fromVariable, want: rules.Skip, msg: "multi_az"},
	})
}
