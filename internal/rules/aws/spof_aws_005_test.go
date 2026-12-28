package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS005(t *testing.T) {
	const rg = "aws_elasticache_replication_group.cache"
	runCases(t, checkAWS005, []ruleCase{
		{name: "fail: both off", r: res(rg, vals{"automatic_failover_enabled": false, "multi_az_enabled": false}, nil), want: rules.Fail, msg: "automatic failover is off and Multi-AZ is off"},
		{name: "fail: both absent, defaults are off", r: res(rg, nil, nil), want: rules.Fail, msg: "automatic failover is off and Multi-AZ is off"},
		{name: "fail: failover on, Multi-AZ absent", r: res(rg, vals{"automatic_failover_enabled": true}, nil), want: rules.Fail, msg: "Multi-AZ is off."},
		{name: "fail: failover off", r: res(rg, vals{"automatic_failover_enabled": false, "multi_az_enabled": true}, nil), want: rules.Fail, msg: "automatic failover is off."},
		{name: "pass: both on", r: res(rg, vals{"automatic_failover_enabled": true, "multi_az_enabled": true}, nil), want: rules.Pass},
		{name: "skip: Multi-AZ unknown", r: unknown(res(rg, vals{"automatic_failover_enabled": true}, nil), "multi_az_enabled"), want: rules.Skip, msg: "multi_az_enabled"},
		{name: "pass: computed global_replication_group_id is ignored", r: unknown(res(rg, vals{"automatic_failover_enabled": true, "multi_az_enabled": true}, nil), "global_replication_group_id"), want: rules.Pass},
		{name: "skip: member of a global replication group", r: res(rg, vals{"global_replication_group_id": "global-cache"}, nil), want: rules.Skip},
	})
}
