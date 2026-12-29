package kubernetes

import (
	"strconv"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const docsBase = "https://registry.terraform.io/providers/hashicorp/kubernetes/latest/docs/resources/"

var (
	workloads = []string{
		"kubernetes_deployment", "kubernetes_deployment_v1",
		"kubernetes_stateful_set", "kubernetes_stateful_set_v1",
	}
	autoscalers = []string{
		"kubernetes_horizontal_pod_autoscaler", "kubernetes_horizontal_pod_autoscaler_v1",
		"kubernetes_horizontal_pod_autoscaler_v2", "kubernetes_horizontal_pod_autoscaler_v2beta2",
	}
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-K8S-001",
			Title:       "Workload runs a single replica",
			Category:    rules.Redundancy,
			Severity:    rules.Medium,
			Provider:    "kubernetes",
			Resources:   workloads,
			Rationale:   "A Deployment or StatefulSet with one replica has one pod. When the node under it fails, or is drained for an upgrade, the workload is down until a new pod has started and is ready.",
			Remediation: "Run 2 or more replicas (replicas, or a horizontal pod autoscaler with min_replicas of 2 or more) and spread the pods over nodes and zones. If the application cannot run more than one copy, record that under ignore in .spofcheck.yaml",
			References: []string{
				docsBase + "deployment_v1#replicas-1",
				docsBase + "stateful_set_v1#replicas-1",
				docsBase + "horizontal_pod_autoscaler_v2#min_replicas-1",
				"https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#replicas",
			},
		},
		Fn: checkK8S001,
	})
}

// namespace reads metadata.namespace. An empty or absent namespace is the
// "default" namespace.
func namespace(r rules.Resource) (ns string, known bool) {
	ns, known, present := rules.GetString(r, "metadata.namespace")
	if !known {
		return "", false
	}
	if !present || ns == "" {
		ns = "default"
	}
	return ns, true
}

// siblings returns the number of instances of the resource block r belongs
// to, r included.
func siblings(r rules.Resource, all rules.Index) int {
	block := plan.ConfigAddress(r.Address)
	n := 0
	for _, other := range all.ByType(r.Type) {
		if plan.ConfigAddress(other.Address) == block {
			n++
		}
	}
	return n
}

func checkK8S001(r rules.Resource, all rules.Index) rules.Result {
	kind := "Deployment"
	if strings.HasPrefix(r.Type, "kubernetes_stateful_set") {
		kind = "StatefulSet"
	}
	name, nameKnown, namePresent := rules.GetString(r, "metadata.name")
	ns, nsKnown := namespace(r)

	// An autoscaler decides the number of pods, whatever replicas says.
	certain := true
	for _, typ := range autoscalers {
		for _, h := range all.ByType(typ) {
			const ref = "spec.scale_target_ref."
			hKind, kindKnown, kindPresent := rules.GetString(h, ref+"kind")
			hName, hNameKnown, hNamePresent := rules.GetString(h, ref+"name")
			hNS, hNSKnown := namespace(h)
			if !kindKnown || !hNameKnown || !hNSKnown || !nameKnown || !namePresent || !nsKnown {
				certain = false
				continue
			}
			if !kindPresent || !hNamePresent || hKind != kind || hName != name || hNS != ns {
				continue
			}
			min, known, present := rules.GetInt(h, "spec.min_replicas")
			if !known {
				return rules.Skipped("spec.min_replicas of autoscaler %s is unknown until apply", h.Address)
			}
			// Absent: "Lower limit for the number of pods that can be set by
			// the autoscaler, defaults to 1".
			// https://registry.terraform.io/providers/hashicorp/kubernetes/latest/docs/resources/horizontal_pod_autoscaler_v2#min_replicas-1
			if !present {
				min = 1
			}
			if min < 2 {
				return rules.Failed("%s can be scaled in to a single pod by its autoscaler (spec.min_replicas = %d). When that pod's node fails or is drained for an upgrade, the workload is down until a new pod is ready.", kind, min)
			}
			return rules.Passed()
		}
	}

	// replicas is a string in this provider, "to be able to distinguish
	// between explicit zero and not specified".
	// https://registry.terraform.io/providers/hashicorp/kubernetes/latest/docs/resources/deployment_v1#replicas-1
	text, known, present := rules.GetString(r, "spec.replicas")
	if !known {
		return rules.SkippedUnknown("spec.replicas")
	}
	// Absent: Kubernetes itself would run one pod, but a count that is left
	// out usually means something outside this plan sets it, so the plan
	// does not say how many pods run.
	if !present || text == "" {
		return rules.Skipped("spec.replicas is not set, so the number of pods is decided outside this plan")
	}
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return rules.Skipped("spec.replicas is not a number")
	}
	switch {
	case n >= 2:
		return rules.Passed()
	case n == 0:
		return rules.Skipped("spec.replicas is 0: the workload is switched off")
	case !certain:
		return rules.Skipped("cannot tell from the plan whether an autoscaler targets this workload")
	}
	// Several instances of one resource block (count or for_each), each with
	// one replica, are a common way to run the members of a cluster that
	// replicates at application level. The plan does not say whether they
	// are, so this is not reported as a single point of failure.
	if n := siblings(r, all); n > 1 {
		return rules.Skipped("one of %d instances of the same resource, each with one replica: they may be the members of one cluster", n)
	}
	return rules.Failed("%s runs a single pod (spec.replicas = 1) and no autoscaler in this Terraform project targets it. When the pod's node fails or is drained for an upgrade, the workload is down until a new pod is ready.", kind)
}
