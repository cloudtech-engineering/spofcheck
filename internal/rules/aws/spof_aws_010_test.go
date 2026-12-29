package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS010(t *testing.T) {
	const ep = "aws_vpc_endpoint.ecr"
	sub := func(name, id, zone string) plan.Resource {
		return res("aws_subnet."+name, vals{"id": id, "availability_zone": zone}, nil)
	}
	a, b, a2 := sub("a", "subnet-a", "eu-central-1a"), sub("b", "subnet-b", "eu-central-1b"), sub("a2", "subnet-a2", "eu-central-1a")
	iface := func(ids ...any) plan.Resource {
		return res(ep, vals{"vpc_endpoint_type": "Interface", "service_name": "com.amazonaws.eu-central-1.ecr.api", "subnet_ids": ids}, nil)
	}
	byRef := func(targets ...string) plan.Resource {
		r := unknown(res(ep, vals{"vpc_endpoint_type": "Interface"}, refs{"subnet_ids": targets}), "subnet_ids")
		return r
	}
	assoc := func(subnet string) plan.Resource {
		return res("aws_vpc_endpoint_subnet_association.extra", nil, refs{"vpc_endpoint_id": {ep}, "subnet_id": {subnet}})
	}
	noZone := unknown(res("aws_subnet.c", vals{"id": "subnet-c"}, nil), "availability_zone", "availability_zone_id")

	runCases(t, checkAWS010, []ruleCase{
		{name: "fail: one subnet", r: iface("subnet-a"), rest: []plan.Resource{a, b}, want: rules.Fail, msg: "com.amazonaws.eu-central-1.ecr.api has network interfaces in one availability zone only (eu-central-1a)"},
		{name: "fail: two subnets in the same zone", r: iface("subnet-a", "subnet-a2"), rest: []plan.Resource{a, a2, b}, want: rules.Fail},
		{name: "fail: by reference, one subnet", r: byRef("aws_subnet.a"), rest: []plan.Resource{a, b}, want: rules.Fail, msg: "its service"},
		{name: "pass: two zones", r: iface("subnet-a", "subnet-b"), rest: []plan.Resource{a, b}, want: rules.Pass},
		{name: "pass: two zones, a third subnet managed elsewhere", r: iface("subnet-a", "subnet-b", "subnet-x"), rest: []plan.Resource{a, b}, want: rules.Pass},
		{name: "pass: second zone through an association", r: byRef("aws_subnet.a"), rest: []plan.Resource{a, b, assoc("aws_subnet.b")}, want: rules.Pass},
		{name: "pass: type absent, default is Gateway", r: res(ep, nil, nil), want: rules.Pass},
		{name: "pass: gateway endpoint", r: res(ep, vals{"vpc_endpoint_type": "Gateway"}, nil), want: rules.Pass},
		{name: "skip: type unknown", r: unknown(res(ep, nil, nil), "vpc_endpoint_type"), want: rules.Skip, msg: "vpc_endpoint_type"},
		{name: "skip: subnets unknown", r: unknown(res(ep, vals{"vpc_endpoint_type": "Interface"}, nil), "subnet_ids"), want: rules.Skip, msg: "subnet_ids"},
		{name: "skip: subnet managed elsewhere", r: iface("subnet-a", "subnet-x"), rest: []plan.Resource{a}, want: rules.Skip, msg: "subnet-x"},
		{name: "skip: subnets through a variable", r: byRef(plan.UnresolvedPrefix + "var.subnets"), want: rules.Skip, msg: "subnet_ids"},
		{name: "skip: zone of a subnet unknown", r: iface("subnet-a", "subnet-c"), rest: []plan.Resource{a, noZone}, want: rules.Skip, msg: "aws_subnet.c"},
		{name: "skip: no subnets", r: iface(), want: rules.Skip},
	})
}
