package aws

import (
	"fmt"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-006",
			Title:       "One zonal NAT gateway serves several availability zones",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "aws",
			Resources:   []string{"aws_nat_gateway"},
			Rationale:   "A zonal NAT gateway lives in one availability zone. When private subnets in other zones route through it and that zone fails, workloads in the healthy zones lose outbound internet access too: no package downloads, no calls to external APIs.",
			Remediation: "Create one NAT gateway per availability zone and route each private subnet through the gateway in its own zone, or set availability_mode = \"regional\"",
			References: []string{
				docs + "nat_gateway#availability_mode-1",
				docs + "route#nat_gateway_id-1",
				"https://docs.aws.amazon.com/vpc/latest/userguide/nat-gateway-basics.html",
			},
		},
		Fn: checkAWS006,
	})
}

func checkAWS006(r rules.Resource, all rules.Index) rules.Result {
	zonal, why := natIsZonal(r)
	if why != "" {
		return rules.SkippedUnknown(why)
	}
	if !zonal {
		return rules.Passed()
	}

	// The gateway's own subnet gives its VPC and its zone.
	subnets, state := follow(all, r, "subnet_id", "aws_subnet")
	if state != linkResolved {
		return rules.Skipped("cannot resolve subnet_id to a subnet in this plan, so the gateway's VPC is not known")
	}
	vpc, ok := commonVPC(all, subnets)
	if !ok {
		return rules.Skipped("cannot resolve the VPC of the gateway's subnet")
	}
	gatewayZone := ""
	if len(subnets) == 1 {
		gatewayZone, _ = subnetZone(subnets[0])
	}

	// "Exactly one NAT gateway in the VPC": every other gateway must be
	// placed before that can be said.
	for _, other := range all.ByType("aws_nat_gateway") {
		if other.Address == r.Address {
			continue
		}
		otherVPC, ok := natVPC(all, other)
		if !ok {
			return rules.Skipped("cannot tell which VPC %s is in", other.Address)
		}
		if otherVPC == vpc {
			// Several gateways share the VPC. Whether each zone uses its own
			// is a finer question this rule does not answer.
			return rules.Passed()
		}
	}

	// Route tables that send traffic through this gateway.
	tables := map[string]bool{}
	uncertain := ""
	note := func(format string, a ...any) {
		if uncertain == "" {
			uncertain = fmt.Sprintf(format, a...)
		}
	}
	for _, route := range all.ByType("aws_route") {
		gws, state := follow(all, route, "nat_gateway_id", "aws_nat_gateway")
		if state == linkUnresolved {
			note("cannot resolve nat_gateway_id of %s", route.Address)
			continue
		}
		if state != linkResolved || !containsAddr(gws, r.Address) {
			continue
		}
		rts, state := follow(all, route, "route_table_id", "aws_route_table")
		if state != linkResolved {
			note("cannot resolve route_table_id of %s", route.Address)
			continue
		}
		for _, rt := range rts {
			tables[rt.Address] = true
		}
	}
	for _, rt := range all.ByType("aws_route_table") {
		switch inlineRouteVia(all, rt, r) {
		case linkResolved:
			tables[rt.Address] = true
		case linkUnresolved:
			note("cannot resolve the inline routes of %s", rt.Address)
		}
	}

	// Subnets associated with those route tables, and their zones.
	names, ids := map[string]bool{}, map[string]bool{}
	for _, assoc := range all.ByType("aws_route_table_association") {
		rts, state := follow(all, assoc, "route_table_id", "aws_route_table")
		if state == linkUnresolved {
			note("cannot resolve route_table_id of %s", assoc.Address)
			continue
		}
		if state != linkResolved {
			continue
		}
		in := 0
		for _, rt := range rts {
			if tables[rt.Address] {
				in++
			}
		}
		if in == 0 {
			continue
		}
		if in != len(rts) {
			note("cannot tell which route table %s uses", assoc.Address)
			continue
		}
		subs, state := follow(all, assoc, "subnet_id", "aws_subnet")
		switch state {
		case linkNone:
			// A gateway association (gateway_id), not a subnet.
			continue
		case linkResolved:
		default:
			note("cannot resolve subnet_id of %s", assoc.Address)
			continue
		}
		for _, s := range subs {
			name, id := subnetZone(s)
			switch {
			case name != "":
				names[name] = true
			case id != "":
				ids[id] = true
			default:
				note("availability zone of %s is unknown until apply", s.Address)
			}
		}
	}

	// Zone names and zone IDs are two labels for the same zones, so they are
	// never added together.
	zones := sortedKeys(names)
	if len(ids) > len(names) {
		zones = sortedKeys(ids)
	}
	if len(zones) >= 2 {
		return rules.Failed("One NAT gateway serves private subnets in %s availability zones (%s). %s", countWord(len(zones)), joinAnd(zones), natImpact(gatewayZone, zones))
	}
	if uncertain != "" {
		return rules.Skipped("%s", uncertain)
	}
	return rules.Passed()
}

// natIsZonal reads availability_mode. A non-empty second value names the
// attribute that is unknown.
func natIsZonal(r rules.Resource) (zonal bool, unknownAttr string) {
	mode, known, present := rules.GetString(r, "availability_mode")
	if known {
		// Absent: "Defaults to zonal".
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/nat_gateway#availability_mode-1
		return !present || mode != "regional", ""
	}
	// availability_mode is computed when omitted. subnet_id settles it:
	// "Required when availability_mode is set to zonal. Must not be set when
	// availability_mode is set to regional."
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/nat_gateway#subnet_id-1
	if len(r.Refs["subnet_id"]) > 0 {
		return true, ""
	}
	if id, known, present := rules.GetString(r, "subnet_id"); known && present && id != "" {
		return true, ""
	}
	return false, "availability_mode"
}

// vpcOf names the VPC that attribute attr of r points at: the address of an
// aws_vpc in the plan, or a literal VPC ID.
func vpcOf(all rules.Index, r rules.Resource, attr string) (string, bool) {
	vpcs, state := follow(all, r, attr, "aws_vpc")
	switch {
	case state == linkResolved && len(vpcs) == 1:
		return "address:" + vpcs[0].Address, true
	case state == linkExternal:
		id, _, _ := rules.GetString(r, attr)
		return "id:" + id, true
	}
	return "", false
}

// commonVPC returns the VPC all subnets share.
func commonVPC(all rules.Index, subnets []rules.Resource) (string, bool) {
	vpc := ""
	for _, s := range subnets {
		v, ok := vpcOf(all, s, "vpc_id")
		if !ok || (vpc != "" && v != vpc) {
			return "", false
		}
		vpc = v
	}
	return vpc, vpc != ""
}

// natVPC finds the VPC of a NAT gateway: through its subnet for a zonal
// gateway, through vpc_id for a regional one.
func natVPC(all rules.Index, gw rules.Resource) (string, bool) {
	if subnets, state := follow(all, gw, "subnet_id", "aws_subnet"); state == linkResolved {
		return commonVPC(all, subnets)
	} else if state != linkNone {
		return "", false
	}
	return vpcOf(all, gw, "vpc_id")
}

// subnetZone returns the subnet's zone name, or failing that its zone ID.
// Both are empty when neither is known at plan time.
func subnetZone(s rules.Resource) (name, id string) {
	if v, known, present := rules.GetString(s, "availability_zone"); known && present && v != "" {
		return v, ""
	}
	if v, known, present := rules.GetString(s, "availability_zone_id"); known && present && v != "" {
		return "", v
	}
	return "", ""
}

// inlineRouteVia reports whether route table rt has an inline route through
// gateway gw. The configuration lists references either per attribute
// ("route.nat_gateway_id") or for the route argument as a whole ("route"),
// depending on how the routes are written.
func inlineRouteVia(all rules.Index, rt, gw rules.Resource) linkState {
	result := linkNone
	for _, key := range []string{"route.nat_gateway_id", "route"} {
		if len(rt.Refs[key]) == 0 {
			continue
		}
		found, ok := all.Related(rt, key, "aws_nat_gateway")
		switch {
		case ok && len(found) == 1 && found[0].Address == gw.Address:
			return linkResolved
		case ok && !containsAddr(found, gw.Address):
			// Points at other gateways only.
		case ok:
			// Several candidates, this gateway among them.
			result = linkUnresolved
		case key == "route.nat_gateway_id":
			result = linkUnresolved
		case len(found) > 0 && containsAddr(found, gw.Address):
			// "route" mixes all targets of all routes; a variable or data
			// source next to the gateway does not hide the gateway.
			if len(found) == 1 {
				return linkResolved
			}
			result = linkUnresolved
		}
	}
	if result != linkNone {
		return result
	}

	// Literal IDs, as in state input.
	gwID, known, present := rules.GetString(gw, "id")
	if !known || !present || gwID == "" {
		return linkNone
	}
	routes, known, _ := rules.GetList(rt, "route")
	if !known {
		return linkNone
	}
	for _, e := range routes {
		if m, isMap := e.(map[string]any); isMap {
			if id, _ := m["nat_gateway_id"].(string); id == gwID {
				return linkResolved
			}
		}
	}
	return linkNone
}

func natImpact(gatewayZone string, zones []string) string {
	if gatewayZone == "" {
		return "If the gateway's zone fails, workloads in the other zones lose outbound access."
	}
	others := 0
	for _, z := range zones {
		if z != gatewayZone {
			others++
		}
	}
	if others == 1 {
		return fmt.Sprintf("If %s fails, workloads in the other zone lose outbound access.", gatewayZone)
	}
	return fmt.Sprintf("If %s fails, workloads in the other %s zones lose outbound access.", gatewayZone, countWord(others))
}
