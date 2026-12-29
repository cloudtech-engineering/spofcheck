package kubernetes

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

type m = map[string]any

func workload(typ, name, ns string, spec m) plan.Resource {
	meta := m{"name": name}
	if ns != "" {
		meta["namespace"] = ns
	}
	return plan.Resource{Address: typ + "." + name, Type: typ, Values: m{"metadata": []any{meta}, "spec": []any{spec}}}
}

func hpa(name, ns, kind, target string, spec m) plan.Resource {
	s := m{"scale_target_ref": []any{m{"kind": kind, "name": target}}}
	for k, v := range spec {
		s[k] = v
	}
	return workload("kubernetes_horizontal_pod_autoscaler_v2", name, ns, s)
}

func TestK8S001(t *testing.T) {
	one := workload("kubernetes_deployment", "api", "prod", m{"replicas": "1"})
	three := workload("kubernetes_deployment_v1", "api", "prod", m{"replicas": "3"})
	set := workload("kubernetes_stateful_set", "db", "", m{"replicas": "1"})
	zero := workload("kubernetes_deployment", "api", "prod", m{"replicas": "0"})
	unset := workload("kubernetes_deployment", "api", "prod", m{})
	empty := workload("kubernetes_deployment", "api", "prod", m{"replicas": ""})
	late := workload("kubernetes_deployment", "api", "prod", m{})
	late.Unknown = m{"spec": []any{m{"replicas": true}}}

	lateTarget := hpa("late", "prod", "Deployment", "x", nil)
	lateTarget.Unknown = m{"spec": []any{m{"scale_target_ref": []any{m{"name": true}}}}}
	lateMin := hpa("api", "prod", "Deployment", "api", nil)
	lateMin.Unknown = m{"spec": []any{m{"min_replicas": true}}}

	node := func(i string) plan.Resource {
		r := workload("kubernetes_stateful_set", "axonserver-"+i, "demo", m{"replicas": "1"})
		r.Address = "module.demo.kubernetes_stateful_set.axonserver[" + i + "]"
		return r
	}
	n0, n1, n2 := node("0"), node("1"), node("2")

	ix := func(rs ...plan.Resource) plan.Index { return plan.NewIndex(rs) }
	for _, tt := range []struct {
		name string
		r    plan.Resource
		ix   plan.Index
		want rules.Status
		msg  string
	}{
		{"fail: one replica", one, ix(one), rules.Fail, "Deployment runs a single pod"},
		{"fail: stateful set, default namespace", set, ix(set), rules.Fail, "StatefulSet runs a single pod"},
		{"fail: autoscaler with min 1 decides, although replicas is 3", three, ix(three, hpa("api", "prod", "Deployment", "api", m{"min_replicas": 1})), rules.Fail, "min_replicas = 1"},
		{"fail: autoscaler without min_replicas, default is 1", one, ix(one, hpa("api", "prod", "Deployment", "api", nil)), rules.Fail, "min_replicas = 1"},
		{"fail: autoscaler in another namespace does not count", one, ix(one, hpa("api", "dev", "Deployment", "api", m{"min_replicas": 3})), rules.Fail, ""},
		{"fail: autoscaler for another kind does not count", one, ix(one, hpa("api", "prod", "StatefulSet", "api", m{"min_replicas": 3})), rules.Fail, ""},
		{"pass: three replicas", three, ix(three), rules.Pass, ""},
		{"pass: one replica, autoscaler keeps two", one, ix(one, hpa("api", "prod", "Deployment", "api", m{"min_replicas": 2})), rules.Pass, ""},
		{"pass: stateful set in the default namespace with an autoscaler", set, ix(set, hpa("db", "default", "StatefulSet", "db", m{"min_replicas": 2})), rules.Pass, ""},
		{"skip: replicas unknown", late, ix(late), rules.Skip, "spec.replicas"},
		{"skip: replicas absent", unset, ix(unset), rules.Skip, "not set"},
		{"skip: replicas empty", empty, ix(empty), rules.Skip, "not set"},
		{"skip: scaled to zero", zero, ix(zero), rules.Skip, "switched off"},
		{"skip: an autoscaler's target is unknown", one, ix(one, lateTarget), rules.Skip, "autoscaler"},
		{"skip: min_replicas unknown", one, ix(one, lateMin), rules.Skip, "min_replicas"},
		{"fail: count of one is still a single pod", n0, ix(n0, set), rules.Fail, ""},
		{"skip: three instances of one resource, one replica each", n1, ix(n0, n1, n2, one), rules.Skip, "one of 3 instances"},
		{"pass: three replicas, some autoscaler unknown", three, ix(three, lateTarget), rules.Pass, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := checkK8S001(tt.r, tt.ix)
			if got.Status != tt.want {
				t.Errorf("status = %v, want %v (%s)", got.Status, tt.want, got.Message)
			}
			if got.Status != rules.Pass && got.Message == "" {
				t.Error("fail and skip results need a message")
			}
			if tt.msg != "" && !strings.Contains(got.Message, tt.msg) {
				t.Errorf("message %q does not contain %q", got.Message, tt.msg)
			}
		})
	}
}
