package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS007(t *testing.T) {
	const table = "aws_dynamodb_table.orders"
	pitr := func(enabled any) vals {
		return vals{"point_in_time_recovery": []any{vals{"enabled": enabled}}}
	}
	enabledUnknown := res(table, vals{"point_in_time_recovery": []any{vals{}}}, nil)
	enabledUnknown.Unknown = vals{"point_in_time_recovery": []any{vals{"enabled": true}}}

	runCases(t, checkAWS007, []ruleCase{
		{name: "fail: enabled false", r: res(table, pitr(false), nil), want: rules.Fail, msg: "turned off"},
		{name: "fail: block absent, default is disabled", r: res(table, nil, nil), want: rules.Fail},
		{name: "fail: block is an empty list", r: res(table, vals{"point_in_time_recovery": []any{}}, nil), want: rules.Fail},
		{name: "pass: enabled true", r: res(table, pitr(true), nil), want: rules.Pass},
		{name: "skip: block computed, unknown until apply", r: unknown(res(table, nil, nil), "point_in_time_recovery"), want: rules.Skip, msg: "point_in_time_recovery"},
		{name: "pass: the lock table of a Terraform S3 backend", r: res(table, vals{"hash_key": "LockID"}, nil), want: rules.Pass},
		{name: "fail: LockID with a range key is not a lock table", r: res(table, vals{"hash_key": "LockID", "range_key": "ts"}, nil), want: rules.Fail},
		{name: "skip: enabled unknown", r: enabledUnknown, want: rules.Skip, msg: "point_in_time_recovery.enabled"},
	})
}
