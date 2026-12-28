package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const (
	natAddr = "aws_nat_gateway.main"
	vpcAddr = "aws_vpc.main"
)

// The gateway as a new resource: availability_mode is computed, subnet_id is
// a reference.
func natGateway(addr, subnet string) plan.Resource {
	return unknown(res(addr, vals{"connectivity_type": "public"}, refs{"subnet_id": {subnet}}), "id", "subnet_id", "availability_mode")
}

func subnet(addr, zone string) plan.Resource {
	s := res(addr, vals{"availability_zone": zone}, refs{"vpc_id": {vpcAddr}})
	if zone == "" {
		s = unknown(res(addr, nil, refs{"vpc_id": {vpcAddr}}), "availability_zone", "availability_zone_id")
	}
	return s
}

func routeTable(addr string) plan.Resource {
	return unknown(res(addr, nil, refs{"vpc_id": {vpcAddr}}), "id", "route")
}

func natRoute(addr, table, gateway string) plan.Resource {
	return res(addr, vals{"destination_cidr_block": "0.0.0.0/0"}, refs{"route_table_id": {table}, "nat_gateway_id": {gateway}})
}

func association(addr, sub, table string) plan.Resource {
	return res(addr, nil, refs{"subnet_id": {sub}, "route_table_id": {table}})
}

// network is a VPC with a public subnet in zone a and one private route
// table shared by a private subnet per given zone, routed through natAddr.
func network(zones ...string) []plan.Resource {
	rs := []plan.Resource{
		res(vpcAddr, vals{"cidr_block": "10.0.0.0/16"}, nil),
		subnet("aws_subnet.public", "eu-west-1a"),
		routeTable("aws_route_table.private"),
		natRoute("aws_route.private_nat", "aws_route_table.private", natAddr),
	}
	for _, z := range zones {
		name := "private_unknown"
		if z != "" {
			name = "private_" + z[len(z)-1:]
		}
		rs = append(rs,
			subnet("aws_subnet."+name, z),
			association("aws_route_table_association."+name, "aws_subnet."+name, "aws_route_table.private"))
	}
	return rs
}

func with(rs []plan.Resource, more ...plan.Resource) []plan.Resource {
	return append(append([]plan.Resource{}, rs...), more...)
}

func without(rs []plan.Resource, addr string) []plan.Resource {
	var out []plan.Resource
	for _, r := range rs {
		if r.Address != addr {
			out = append(out, r)
		}
	}
	return out
}

func TestAWS006(t *testing.T) {
	gw := natGateway(natAddr, "aws_subnet.public")
	three := network("eu-west-1a", "eu-west-1b", "eu-west-1c")
	two := network("eu-west-1a", "eu-west-1b")

	// The same three-zone network written with count and inline routes.
	counted := []plan.Resource{res(vpcAddr, nil, nil), subnet("aws_subnet.public", "eu-west-1a")}
	for i, z := range []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"} {
		idx := "[" + string(rune('0'+i)) + "]"
		rt := routeTable("aws_route_table.private" + idx)
		rt.Refs["route.nat_gateway_id"] = []string{natAddr}
		counted = append(counted, rt,
			subnet("aws_subnet.private"+idx, z),
			association("aws_route_table_association.private"+idx, "aws_subnet.private", "aws_route_table.private"))
	}

	// State input: everything is a literal ID and nothing is unknown.
	stateGW := res(natAddr, vals{"id": "nat-1", "subnet_id": "subnet-pub", "availability_mode": "zonal"}, nil)
	state := []plan.Resource{
		res(vpcAddr, vals{"id": "vpc-1"}, nil),
		res("aws_subnet.public", vals{"id": "subnet-pub", "vpc_id": "vpc-1", "availability_zone": "eu-west-1a"}, nil),
		res("aws_subnet.a", vals{"id": "subnet-a", "vpc_id": "vpc-1", "availability_zone": "eu-west-1a"}, nil),
		res("aws_subnet.b", vals{"id": "subnet-b", "vpc_id": "vpc-1", "availability_zone": "eu-west-1b"}, nil),
		res("aws_route_table.private", vals{"id": "rtb-1", "vpc_id": "vpc-1", "route": []any{
			vals{"cidr_block": "0.0.0.0/0", "nat_gateway_id": "nat-1", "gateway_id": ""}}}, nil),
		res("aws_route_table_association.a", vals{"subnet_id": "subnet-a", "route_table_id": "rtb-1"}, nil),
		res("aws_route_table_association.b", vals{"subnet_id": "subnet-b", "route_table_id": "rtb-1"}, nil),
	}

	otherVPCGateway := []plan.Resource{
		res("aws_vpc.other", nil, nil),
		res("aws_subnet.other", vals{"availability_zone": "eu-west-1b"}, refs{"vpc_id": {"aws_vpc.other"}}),
		natGateway("aws_nat_gateway.other", "aws_subnet.other"),
	}

	runCases(t, checkAWS006, []ruleCase{
		{name: "fail: three zones through one gateway", r: gw, rest: three, want: rules.Fail,
			msg: "One NAT gateway serves private subnets in three availability zones (eu-west-1a, eu-west-1b and eu-west-1c). If eu-west-1a fails, workloads in the other two zones lose outbound access."},
		{name: "fail: two zones", r: gw, rest: two, want: rules.Fail,
			msg: "If eu-west-1a fails, workloads in the other zone lose outbound access."},
		{name: "fail: availability_mode absent, default is zonal", r: res(natAddr, nil, refs{"subnet_id": {"aws_subnet.public"}}), rest: two, want: rules.Fail},
		{name: "fail: explicit zonal", r: res(natAddr, vals{"availability_mode": "zonal"}, refs{"subnet_id": {"aws_subnet.public"}}), rest: two, want: rules.Fail},
		{name: "fail: counted tables with inline routes", r: gw, rest: counted, want: rules.Fail, msg: "three availability zones"},
		{name: "fail: state input with literal IDs", r: stateGW, rest: state, want: rules.Fail, msg: "two availability zones"},
		{name: "fail: a gateway in another VPC does not help", r: gw, rest: with(two, otherVPCGateway...), want: rules.Fail},
		{name: "fail: known zones are enough even if one is unknown", r: gw, rest: network("eu-west-1a", "eu-west-1b", ""), want: rules.Fail, msg: "two availability zones"},
		{name: "fail: gateway zone unknown, generic impact", r: gw,
			rest: with(without(two, "aws_subnet.public"), subnet("aws_subnet.public", "")),
			want: rules.Fail, msg: "If the gateway's zone fails"},

		{name: "pass: regional gateway", r: res(natAddr, vals{"availability_mode": "regional"}, refs{"vpc_id": {vpcAddr}}), rest: three, want: rules.Pass},
		{name: "pass: all private subnets in one zone", r: gw, rest: network("eu-west-1a"), want: rules.Pass},
		{name: "pass: nothing routes through the gateway", r: gw, rest: without(two, "aws_route.private_nat"), want: rules.Pass},
		{name: "pass: a second gateway in the same VPC", r: gw,
			rest: with(two, subnet("aws_subnet.public_b", "eu-west-1b"), natGateway("aws_nat_gateway.b", "aws_subnet.public_b")),
			want: rules.Pass},
		{name: "pass: one gateway per zone from a counted resource", r: natGateway("aws_nat_gateway.main[0]", "aws_subnet.public"),
			rest: []plan.Resource{
				res(vpcAddr, nil, nil),
				subnet("aws_subnet.public[0]", "eu-west-1a"), subnet("aws_subnet.public[1]", "eu-west-1b"),
				natGateway("aws_nat_gateway.main[1]", "aws_subnet.public"),
			},
			want: rules.Pass},

		{name: "skip: availability_mode unknown and no subnet", r: unknown(res(natAddr, nil, nil), "availability_mode", "subnet_id"), rest: two, want: rules.Skip, msg: "availability_mode"},
		{name: "skip: gateway subnet comes from a variable", r: natGateway(natAddr, plan.UnresolvedPrefix+"var.public_subnet_id"), rest: two, want: rules.Skip, msg: "subnet_id"},
		{name: "skip: gateway subnet is outside the plan", r: res(natAddr, vals{"subnet_id": "subnet-0abc"}, nil), rest: two, want: rules.Skip},
		{name: "skip: VPC of the subnet comes from a module output", r: gw,
			rest: with(without(two, "aws_subnet.public"), res("aws_subnet.public", vals{"availability_zone": "eu-west-1a"}, refs{"vpc_id": {plan.UnresolvedPrefix + "module.vpc.vpc_id"}})),
			want: rules.Skip, msg: "VPC"},
		{name: "skip: another gateway cannot be placed", r: gw,
			rest: with(two, natGateway("aws_nat_gateway.b", plan.UnresolvedPrefix+"var.subnet_b")),
			want: rules.Skip, msg: "aws_nat_gateway.b"},
		{name: "skip: one known zone and one unknown", r: gw, rest: network("eu-west-1a", ""), want: rules.Skip, msg: "availability zone of aws_subnet.private_unknown"},
		{name: "skip: a route targets an unresolved gateway", r: gw,
			rest: with(network("eu-west-1a"), natRoute("aws_route.other", "aws_route_table.private", plan.UnresolvedPrefix+"local.nat_id")),
			want: rules.Skip, msg: "aws_route.other"},
		{name: "skip: an association uses an unresolved subnet", r: gw,
			rest: with(network("eu-west-1a"), association("aws_route_table_association.x", plan.UnresolvedPrefix+"var.subnet", "aws_route_table.private")),
			want: rules.Skip, msg: "aws_route_table_association.x"},
		{name: "skip: one association refers to several counted subnets", r: gw,
			rest: with(network("eu-west-1a"),
				subnet("aws_subnet.data[0]", "eu-west-1b"), subnet("aws_subnet.data[1]", "eu-west-1c"),
				association("aws_route_table_association.data", "aws_subnet.data", "aws_route_table.private")),
			want: rules.Skip, msg: "aws_route_table_association.data"},
	})
}
