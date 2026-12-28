package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS004(t *testing.T) {
	const cluster = "aws_rds_cluster.main"
	aurora := func(extra vals) plan.Resource {
		v := vals{"engine": "aurora-postgresql", "engine_mode": "provisioned", "cluster_identifier": "orders"}
		for k, x := range extra {
			v[k] = x
		}
		return res(cluster, v, nil)
	}
	byRef := func(addr, target string) plan.Resource {
		return unknown(res(addr, nil, refs{"cluster_identifier": {target}}), "cluster_identifier")
	}
	byName := func(addr, name string) plan.Resource {
		return res(addr, vals{"cluster_identifier": name}, nil)
	}
	other := res("aws_rds_cluster.other", vals{"engine": "aurora-mysql", "cluster_identifier": "billing"}, nil)

	runCases(t, checkAWS004, []ruleCase{
		{name: "fail: one instance by reference", r: aurora(nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a", cluster)},
			want: rules.Fail, msg: "one instance (aws_rds_cluster_instance.a)"},
		{name: "fail: second instance belongs to another cluster", r: aurora(nil),
			rest: []plan.Resource{other, byRef("aws_rds_cluster_instance.a", cluster), byRef("aws_rds_cluster_instance.b", "aws_rds_cluster.other")},
			want: rules.Fail},
		{name: "fail: engine_mode absent defaults to provisioned", r: res(cluster, vals{"engine": "aurora-mysql"}, nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a", cluster)},
			want: rules.Fail},
		{name: "pass: two instances from one counted resource", r: aurora(nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a[0]", cluster), byRef("aws_rds_cluster_instance.a[1]", cluster)},
			want: rules.Pass},
		{name: "pass: one by reference, one by literal name", r: aurora(nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a", cluster), byName("aws_rds_cluster_instance.b", "orders")},
			want: rules.Pass},
		{name: "pass: literal matches the cluster id (state input)", r: aurora(vals{"id": "orders-id", "cluster_identifier": nil}),
			rest: []plan.Resource{byName("aws_rds_cluster_instance.a", "orders-id"), byName("aws_rds_cluster_instance.b", "orders-id")},
			want: rules.Pass},
		{name: "skip: an instance points at a variable", r: aurora(nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a", cluster), byRef("aws_rds_cluster_instance.b", plan.UnresolvedPrefix+"var.cluster_id")},
			want: rules.Skip, msg: "aws_rds_cluster_instance.b"},
		{name: "skip: an instance has an unknown cluster_identifier and no reference", r: aurora(nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a", cluster), unknown(res("aws_rds_cluster_instance.b", nil, nil), "cluster_identifier")},
			want: rules.Skip},
		{name: "skip: reference to a counted cluster resource", r: res("aws_rds_cluster.shard[0]", vals{"engine": "aurora-mysql"}, nil),
			rest: []plan.Resource{res("aws_rds_cluster.shard[1]", vals{"engine": "aurora-mysql"}, nil), byRef("aws_rds_cluster_instance.a[0]", "aws_rds_cluster.shard"), byRef("aws_rds_cluster_instance.a[1]", "aws_rds_cluster.shard")},
			want: rules.Skip},
		{name: "skip: literal cannot be compared with a generated cluster name", r: unknown(res(cluster, vals{"engine": "aurora-mysql"}, nil), "cluster_identifier", "id"),
			rest: []plan.Resource{byName("aws_rds_cluster_instance.a", "orders")},
			want: rules.Skip},
		{name: "skip: no instances in the plan", r: aurora(nil), want: rules.Skip, msg: "managed elsewhere"},
		{name: "skip: Serverless v1", r: aurora(vals{"engine_mode": "serverless"}), want: rules.Skip, msg: "Serverless v1"},
		{name: "skip: engine_mode unknown", r: unknown(aurora(vals{"engine_mode": nil}), "engine_mode"), want: rules.Skip, msg: "engine_mode"},
		{name: "skip: Multi-AZ DB cluster by engine", r: res(cluster, vals{"engine": "postgres", "db_cluster_instance_class": "db.m6gd.large"}, nil), want: rules.Skip, msg: "Multi-AZ DB cluster"},
		{name: "pass: two unresolved instances do not matter once two are known", r: aurora(nil),
			rest: []plan.Resource{byRef("aws_rds_cluster_instance.a", cluster), byRef("aws_rds_cluster_instance.b", cluster), byRef("aws_rds_cluster_instance.c", plan.UnresolvedPrefix+"module.x.id")},
			want: rules.Pass},
	})
}
