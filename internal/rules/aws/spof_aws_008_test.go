package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS008Groups(t *testing.T) {
	const asg, ng = "aws_autoscaling_group.web", "aws_eks_node_group.workers"
	scaling := func(min any) vals {
		return vals{"scaling_config": []any{vals{"min_size": min, "max_size": float64(6), "desired_size": float64(3)}}}
	}
	ngUnknown := res(ng, vals{"scaling_config": []any{vals{}}}, nil)
	ngUnknown.Unknown = vals{"scaling_config": []any{vals{"min_size": true}}}

	runCases(t, checkAWS008, []ruleCase{
		{name: "fail: ASG min_size 1", r: res(asg, vals{"min_size": float64(1)}, nil), want: rules.Fail, msg: "min_size = 1"},
		{name: "fail: ASG min_size 0", r: res(asg, vals{"min_size": float64(0)}, nil), want: rules.Fail},
		{name: "pass: ASG min_size 2", r: res(asg, vals{"min_size": float64(2)}, nil), want: rules.Pass},
		{name: "skip: ASG min_size unknown", r: unknown(res(asg, nil, nil), "min_size"), want: rules.Skip, msg: "min_size"},
		{name: "skip: ASG min_size absent, required with no default", r: res(asg, nil, nil), want: rules.Skip},
		{name: "fail: node group min_size 1", r: res(ng, scaling(float64(1)), nil), want: rules.Fail, msg: "scaling_config.min_size = 1"},
		{name: "pass: node group min_size 3", r: res(ng, scaling(float64(3)), nil), want: rules.Pass},
		{name: "skip: node group min_size unknown", r: ngUnknown, want: rules.Skip},
		{name: "skip: node group scaling_config absent", r: res(ng, nil, nil), want: rules.Skip},
	})
}

func TestAWS008ECS(t *testing.T) {
	const svc = "aws_ecs_service.api"
	service := func(count any) plan.Resource {
		v := vals{"name": "api", "cluster": "arn:aws:ecs:eu-west-1:111122223333:cluster/prod"}
		if count != nil {
			v["desired_count"] = count
		}
		return res(svc, v, nil)
	}
	target := func(addr, id string, min float64, r refs) plan.Resource {
		v := vals{"service_namespace": "ecs", "scalable_dimension": "ecs:service:DesiredCount", "min_capacity": min}
		t := res(addr, v, r)
		if id == "" {
			return unknown(t, "resource_id")
		}
		v["resource_id"] = id
		return t
	}
	const tgt = "aws_appautoscaling_target.api"

	runCases(t, checkAWS008, []ruleCase{
		{name: "fail: desired_count 1", r: service(float64(1)), want: rules.Fail, msg: "desired_count = 1"},
		{name: "fail: desired_count absent, default is 0", r: service(nil), want: rules.Fail, msg: "desired_count = 0"},
		{name: "pass: desired_count 2", r: service(float64(2)), want: rules.Pass},
		{name: "skip: desired_count unknown", r: unknown(service(nil), "desired_count"), want: rules.Skip, msg: "desired_count"},
		{name: "skip: DAEMON service", r: res(svc, vals{"name": "agent", "scheduling_strategy": "DAEMON"}, nil), want: rules.Skip, msg: "DAEMON"},
		{name: "skip: scheduling_strategy unknown", r: unknown(service(float64(1)), "scheduling_strategy"), want: rules.Skip},

		{name: "fail: target min_capacity 1 overrides desired_count 3", r: service(float64(3)),
			rest: []plan.Resource{target(tgt, "service/prod/api", 1, nil)},
			want: rules.Fail, msg: "min_capacity = 1 on " + tgt},
		{name: "pass: target min_capacity 2 overrides desired_count 1", r: service(float64(1)),
			rest: []plan.Resource{target(tgt, "service/prod/api", 2, nil)},
			want: rules.Pass},
		{name: "pass: target matched by reference, resource_id unknown", r: service(float64(1)),
			rest: []plan.Resource{target(tgt, "", 2, refs{"resource_id": {"aws_ecs_cluster.prod", svc}})},
			want: rules.Pass},
		{name: "skip: matched target with unknown min_capacity", r: service(float64(3)),
			rest: []plan.Resource{unknown(target(tgt, "service/prod/api", 0, nil), "min_capacity")},
			want: rules.Skip, msg: "min_capacity"},
		{name: "fail: target of another service is ignored", r: service(float64(1)),
			rest: []plan.Resource{target(tgt, "service/prod/worker", 4, nil)},
			want: rules.Fail, msg: "desired_count = 1"},
		{name: "fail: same service name in another cluster is ignored", r: service(float64(1)),
			rest: []plan.Resource{target(tgt, "service/staging/api", 4, nil)},
			want: rules.Fail, msg: "desired_count = 1"},
		{name: "fail: target of another namespace is ignored", r: service(float64(1)),
			rest: []plan.Resource{{Address: "aws_appautoscaling_target.table", Type: "aws_appautoscaling_target", Values: vals{"service_namespace": "dynamodb", "min_capacity": float64(5)}, Unknown: vals{"resource_id": true}}},
			want: rules.Fail},
		{name: "skip: target that cannot be attributed", r: service(float64(3)),
			rest: []plan.Resource{target(tgt, "", 1, refs{"resource_id": {plan.UnresolvedPrefix + "var.service_name"}})},
			want: rules.Skip, msg: tgt},
		{name: "skip: service cluster unknown and two services share the name",
			r: unknown(res(svc, vals{"name": "api", "desired_count": float64(1)}, nil), "cluster"),
			rest: []plan.Resource{
				unknown(res("aws_ecs_service.api_canary", vals{"name": "api"}, nil), "cluster"),
				target(tgt, "service/prod/api", 2, nil)},
			want: rules.Skip},
		{name: "pass: service cluster unknown, name is unique",
			r:    unknown(res(svc, vals{"name": "api", "desired_count": float64(1)}, nil), "cluster"),
			rest: []plan.Resource{target(tgt, "service/prod/api", 2, nil)},
			want: rules.Pass},
	})
}
