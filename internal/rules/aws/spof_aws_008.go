package aws

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-008",
			Title:       "Compute group can run with fewer than two instances",
			Category:    rules.Capacity,
			Severity:    rules.Medium,
			Provider:    "aws",
			Resources:   []string{"aws_autoscaling_group", "aws_eks_node_group", "aws_ecs_service"},
			Rationale:   "A group that is allowed to run a single instance, node or task has no spare capacity. When that one copy fails or its availability zone has a problem, the workload is down until a replacement has started.",
			Remediation: "Set the minimum (min_size, scaling_config.min_size, desired_count or the autoscaling target's min_capacity) to 2 or more",
			References: []string{
				docs + "autoscaling_group#min_size-1",
				docs + "eks_node_group#min_size-1",
				docs + "ecs_service#desired_count-1",
				docs + "appautoscaling_target#min_capacity-1",
				"https://docs.aws.amazon.com/wellarchitected/latest/reliability-pillar/rel_fault_isolation_multiaz_region_system.html",
			},
		},
		Fn: checkAWS008,
	})
}

func checkAWS008(r rules.Resource, all rules.Index) rules.Result {
	switch r.Type {
	case "aws_autoscaling_group":
		return minimumOf(r, "min_size", "Auto Scaling group", "instances")
	case "aws_eks_node_group":
		return minimumOf(r, "scaling_config.min_size", "EKS node group", "nodes")
	case "aws_ecs_service":
		return checkECSService(r, all)
	}
	return rules.Skipped("resource type %s is not covered by this rule", r.Type)
}

// minimumOf checks a required minimum size attribute.
func minimumOf(r rules.Resource, attr, what, unit string) rules.Result {
	n, known, present := rules.GetInt(r, attr)
	if !known {
		return rules.SkippedUnknown(attr)
	}
	if !present {
		// The attribute is required on both resources and has no default,
		// so there is nothing to evaluate.
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/autoscaling_group#min_size-1
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/eks_node_group#min_size-1
		return rules.Skipped("%s is not set", attr)
	}
	if n < 2 {
		return rules.Failed("%s can run with fewer than two %s (%s = %d). One failure takes the workload down until a replacement starts.", what, unit, attr, n)
	}
	return rules.Passed()
}

func checkECSService(r rules.Resource, all rules.Index) rules.Result {
	strategy, known, present := rules.GetString(r, "scheduling_strategy")
	if !known {
		return rules.SkippedUnknown("scheduling_strategy")
	}
	// Absent: "Defaults to REPLICA", which is checked.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/ecs_service#scheduling_strategy-1
	if present && strategy == "DAEMON" {
		return rules.Skipped("DAEMON service; it runs one task per container instance")
	}

	// With Application Auto Scaling, the target's min_capacity is the floor
	// and desired_count is only the starting value.
	targets, unattributed := ecsTargets(r, all)
	if len(targets) > 0 {
		lowest, from := 0, ""
		for _, t := range targets {
			n, known, present := rules.GetInt(t, "min_capacity")
			if !known || !present {
				return rules.Skipped("min_capacity of %s is unknown until apply", t.Address)
			}
			if from == "" || n < lowest {
				lowest, from = n, t.Address
			}
		}
		if lowest < 2 {
			return rules.Failed("ECS service can scale in to fewer than two tasks (min_capacity = %d on %s). One failure takes the workload down until a replacement starts.", lowest, from)
		}
		return rules.Passed()
	}
	if unattributed != "" {
		return rules.Skipped("cannot tell whether %s scales this service", unattributed)
	}

	n, known, present := rules.GetInt(r, "desired_count")
	if !known {
		return rules.SkippedUnknown("desired_count")
	}
	// Absent: "Defaults to 0".
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/ecs_service#desired_count-1
	if !present {
		n = 0
	}
	if n < 2 {
		return rules.Failed("ECS service runs fewer than two tasks (desired_count = %d). One failure takes the workload down until a replacement starts.", n)
	}
	return rules.Passed()
}

// ecsTargets returns the aws_appautoscaling_target resources that scale
// service svc, and the address of the first target that may or may not.
func ecsTargets(svc rules.Resource, all rules.Index) (targets []rules.Resource, unattributed string) {
	for _, t := range all.ByType("aws_appautoscaling_target") {
		if ns, known, present := rules.GetString(t, "service_namespace"); known && present && ns != "ecs" {
			continue
		}
		switch ecsTargetMatch(svc, t, all) {
		case memberYes:
			targets = append(targets, t)
		case memberUnknown:
			if unattributed == "" {
				unattributed = t.Address
			}
		}
	}
	return targets, unattributed
}

// ecsTargetMatch decides whether target t scales service svc. A known
// resource_id has the form service/<cluster name>/<service name>.
// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/appautoscaling_target#resource_id-1
func ecsTargetMatch(svc, t rules.Resource, all rules.Index) membership {
	byRef := memberUnknown
	if len(t.Refs["resource_id"]) > 0 {
		found, ok := all.Related(t, "resource_id", "aws_ecs_service")
		switch {
		case ok && !containsAddr(found, svc.Address):
			byRef = memberNo
		case ok && len(found) == 1:
			byRef = memberYes
		}
	}

	id, known, present := rules.GetString(t, "resource_id")
	if !known || !present {
		return byRef
	}
	parts := strings.Split(id, "/")
	if len(parts) != 3 || parts[0] != "service" {
		return memberNo
	}
	name, known, present := rules.GetString(svc, "name")
	if !known || !present {
		return byRef
	}
	if parts[2] != name {
		return memberNo
	}

	cluster, known, present := rules.GetString(svc, "cluster")
	switch {
	case known && present:
		// cluster is an ARN or a name.
		if cluster[strings.LastIndex(cluster, "/")+1:] == parts[1] {
			return memberYes
		}
		return memberNo
	case known:
		// Absent and not computed here (state input): the service runs in
		// the cluster named "default".
		if parts[1] == "default" {
			return memberYes
		}
		return memberNo
	}
	// The service's cluster is unknown until apply. A reference settles it;
	// failing that, the name does when no other service shares it.
	if byRef != memberUnknown {
		return byRef
	}
	for _, other := range all.ByType("aws_ecs_service") {
		if other.Address == svc.Address {
			continue
		}
		if otherName, known, present := rules.GetString(other, "name"); !known || !present || otherName == name {
			return memberUnknown
		}
	}
	return memberYes
}
