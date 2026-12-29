package aws

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-010",
			Title:       "Interface VPC endpoint is in a single availability zone",
			Category:    rules.Redundancy,
			Severity:    rules.Medium,
			Provider:    "aws",
			Resources:   []string{"aws_vpc_endpoint"},
			Rationale:   "An interface endpoint has one network interface in each subnet it is given. With subnets in one availability zone only, an outage of that zone removes the endpoint, and workloads in the healthy zones can no longer reach the service through it.",
			Remediation: "List subnets in two or more availability zones in subnet_ids",
			References: []string{
				docs + "vpc_endpoint#subnet_ids-1",
				"https://docs.aws.amazon.com/vpc/latest/privatelink/interface-endpoints.html",
			},
		},
		Fn: checkAWS010,
	})
}

func checkAWS010(r rules.Resource, all rules.Index) rules.Result {
	typ, known, present := rules.GetString(r, "vpc_endpoint_type")
	if !known {
		return rules.SkippedUnknown("vpc_endpoint_type")
	}
	// Absent: the default is Gateway. A gateway endpoint is a route table
	// entry with no network interface, so it has no zone to lose.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/vpc_endpoint#vpc_endpoint_type-1
	if !present || typ != "Interface" {
		return rules.Passed()
	}

	subnets := map[string]rules.Resource{}
	uncertain := ""
	note := func(format string, a ...any) {
		if uncertain == "" {
			uncertain = rules.Skipped(format, a...).Message
		}
	}

	// Subnets listed on the endpoint. A reference to a resource with count
	// or for_each brings all of its instances: that can only add zones, so
	// it can hide a finding and never invent one.
	switch ids, idsKnown, _ := rules.GetStrings(r, "subnet_ids"); {
	case len(r.Refs["subnet_ids"]) > 0:
		found, ok := all.Related(r, "subnet_ids", "aws_subnet")
		if !ok {
			note("cannot resolve every subnet in subnet_ids")
		}
		for _, s := range found {
			subnets[s.Address] = s
		}
	case !idsKnown:
		note("subnet_ids is unknown until apply")
	default:
		for _, id := range ids {
			s, ok := subnetByID(all, id)
			if !ok {
				note("subnet %s is not in this Terraform project, so its availability zone is not known", id)
				continue
			}
			subnets[s.Address] = s
		}
	}

	// Subnets attached with aws_vpc_endpoint_subnet_association.
	for _, assoc := range all.ByType("aws_vpc_endpoint_subnet_association") {
		eps, state := follow(all, assoc, "vpc_endpoint_id", "aws_vpc_endpoint")
		if state == linkUnresolved {
			note("cannot resolve vpc_endpoint_id of %s", assoc.Address)
			continue
		}
		if state != linkResolved || !containsAddr(eps, r.Address) {
			continue
		}
		found, state := follow(all, assoc, "subnet_id", "aws_subnet")
		if state != linkResolved {
			note("cannot resolve subnet_id of %s", assoc.Address)
			continue
		}
		for _, s := range found {
			subnets[s.Address] = s
		}
	}

	names, ids := map[string]bool{}, map[string]bool{}
	for _, s := range subnets {
		switch name, id := subnetZone(s); {
		case name != "":
			names[name] = true
		case id != "":
			ids[id] = true
		default:
			note("the availability zone of %s is unknown until apply", s.Address)
		}
	}
	if len(names) >= 2 || len(ids) >= 2 {
		return rules.Passed()
	}
	if uncertain != "" {
		return rules.Result{Status: rules.Skip, Message: uncertain}
	}
	if len(names)+len(ids) != 1 {
		// No subnet at all, or one zone by name and one by ID, which cannot
		// be compared.
		return rules.Skipped("cannot tell which availability zones the endpoint's subnets are in")
	}
	zone := append(sortedKeys(names), sortedKeys(ids)...)[0]
	service, _, _ := rules.GetString(r, "service_name")
	if service == "" {
		service = "its service"
	}
	return rules.Failed("Interface endpoint for %s has network interfaces in one availability zone only (%s). If that zone fails, nothing in the VPC can reach the service through the endpoint.", service, zone)
}

// subnetByID finds the aws_subnet with this ID.
func subnetByID(all rules.Index, id string) (rules.Resource, bool) {
	for _, s := range all.ByType("aws_subnet") {
		if v, known, present := rules.GetString(s, "id"); known && present && v == id {
			return s, true
		}
	}
	return rules.Resource{}, false
}
