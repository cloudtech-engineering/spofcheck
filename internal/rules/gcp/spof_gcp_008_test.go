package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP008ZonalGroup(t *testing.T) {
	runCases(t, checkGCP008, plan.NewIndex(nil), []ruleCase{
		{name: "fail: zonal group of one", r: plan.Resource{Type: zonalMIG, Values: m{"zone": "europe-west1-b", "target_size": float64(1)}}, want: rules.Fail},
		{name: "fail: zonal group at any size", r: plan.Resource{Type: zonalMIG, Values: m{"zone": "europe-west1-b", "target_size": float64(6)}}, want: rules.Fail},
		{name: "fail: zonal group, target_size unknown", r: plan.Resource{Type: zonalMIG, Values: m{"zone": "europe-west1-b"}, Unknown: m{"target_size": true}}, want: rules.Fail},
	})
}

func scaler(addr string, refs []string, target any, policy m) plan.Resource {
	r := plan.Resource{Address: addr, Type: regionScaler, Values: m{"autoscaling_policy": block(policy)}}
	if refs != nil {
		r.Refs = map[string][]string{"target": refs}
		r.Unknown = m{"target": true}
	} else if target != nil {
		r.Values["target"] = target
	} else {
		r.Unknown = m{"target": true}
	}
	return r
}

func TestGCP008RegionalGroup(t *testing.T) {
	mig := func(name string, values m, unknown m) plan.Resource {
		if values == nil {
			values = m{}
		}
		values["name"] = name
		return plan.Resource{Address: regionalMIG + "." + name, Type: regionalMIG, Values: values, Unknown: unknown}
	}
	computed := m{"target_size": true}

	web := mig("web", nil, computed)
	api := mig("api", nil, computed)
	one := mig("one", m{"target_size": float64(1)}, nil)
	three := mig("three", m{"target_size": float64(3)}, nil)
	bare := mig("bare", nil, nil)
	lonely := mig("lonely", nil, computed)
	off := mig("off", m{"target_size": float64(1)}, nil)
	literal := mig("literal", nil, computed)
	unknownMin := mig("unknownmin", nil, computed)

	base := []plan.Resource{
		web, api, one, three, bare, lonely, off, literal, unknownMin,
		scaler("google_compute_region_autoscaler.web", []string{web.Address}, nil, m{"min_replicas": float64(2), "max_replicas": float64(6)}),
		scaler("google_compute_region_autoscaler.api", []string{api.Address}, nil, m{"min_replicas": float64(1), "max_replicas": float64(6)}),
		scaler("google_compute_region_autoscaler.off", []string{off.Address}, nil, m{"min_replicas": float64(3), "max_replicas": float64(6), "mode": "OFF"}),
		scaler("google_compute_region_autoscaler.literal", nil, "projects/p/regions/europe-west1/instanceGroupManagers/literal", m{"min_replicas": float64(1), "max_replicas": float64(4)}),
		{
			Address: "google_compute_region_autoscaler.unknownmin", Type: regionScaler,
			Values:  m{"autoscaling_policy": block(m{"max_replicas": float64(4)})},
			Unknown: m{"target": true, "autoscaling_policy": block(m{"min_replicas": true})},
			Refs:    map[string][]string{"target": {unknownMin.Address}},
		},
	}
	runCases(t, checkGCP008, plan.NewIndex(base), []ruleCase{
		{name: "pass: autoscaler min_replicas 2", r: web, want: rules.Pass},
		{name: "fail: autoscaler min_replicas 1", r: api, want: rules.Fail, msg: "min_replicas = 1"},
		{name: "fail: autoscaler matched by literal target URL", r: literal, want: rules.Fail},
		{name: "fail: target_size 1, no autoscaler", r: one, want: rules.Fail, msg: "target_size = 1"},
		{name: "fail: target_size 1, autoscaler is OFF", r: off, want: rules.Fail, msg: "target_size = 1"},
		{name: "fail: target_size absent, default is 0", r: bare, want: rules.Fail, msg: "target_size = 0"},
		{name: "pass: target_size 3, no autoscaler", r: three, want: rules.Pass},
		{name: "skip: target_size computed, no autoscaler", r: lonely, want: rules.Skip, msg: "target_size"},
		{name: "skip: autoscaler min_replicas unknown", r: unknownMin, want: rules.Skip, msg: "min_replicas"},
	})

	// An autoscaler whose target goes through a module output or a variable
	// may or may not point at the group: never a finding.
	unresolved := append([]plan.Resource{}, base...)
	unresolved = append(unresolved, scaler("google_compute_region_autoscaler.mystery", []string{plan.UnresolvedPrefix + "module.compute.mig_id"}, nil, m{"min_replicas": float64(1)}))
	runCases(t, checkGCP008, plan.NewIndex(unresolved), []ruleCase{
		{name: "skip: unresolved autoscaler, target_size 1", r: one, want: rules.Skip, msg: "autoscaler"},
		{name: "skip: unresolved autoscaler, target_size 3", r: three, want: rules.Skip},
		{name: "pass: own autoscaler found despite an unresolved one", r: web, want: rules.Pass},
	})

	// An autoscaler with an unknown target and no reference at all.
	opaque := append([]plan.Resource{}, base...)
	opaque = append(opaque, scaler("google_compute_region_autoscaler.opaque", nil, nil, m{"min_replicas": float64(1)}))
	runCases(t, checkGCP008, plan.NewIndex(opaque), []ruleCase{
		{name: "skip: autoscaler with unknown target", r: one, want: rules.Skip},
	})
}

func TestGCP008NodePool(t *testing.T) {
	regional := plan.Resource{Address: "google_container_cluster.regional", Type: gkeCluster,
		Values: m{"name": "regional", "location": "europe-west1"}, Unknown: m{"node_locations": true}}
	regionalOneZone := plan.Resource{Address: "google_container_cluster.pinned", Type: gkeCluster,
		Values: m{"name": "pinned", "location": "europe-west1", "node_locations": []any{"europe-west1-b"}}}
	zonal := plan.Resource{Address: "google_container_cluster.zonal", Type: gkeCluster,
		Values: m{"name": "zonal", "location": "europe-west1-b"}, Unknown: m{"node_locations": true}}
	multiZonal := plan.Resource{Address: "google_container_cluster.multi", Type: gkeCluster,
		Values: m{"name": "multi", "location": "europe-west1-b", "node_locations": []any{"europe-west1-c"}}}
	noLocation := plan.Resource{Address: "google_container_cluster.nolocation", Type: gkeCluster,
		Values: m{"name": "nolocation"}, Unknown: m{"location": true, "node_locations": true}}
	exprZones := plan.Resource{Address: "google_container_cluster.expr", Type: gkeCluster,
		Values: m{"name": "expr", "location": "europe-west1-b"}, Unknown: m{"node_locations": true},
		Refs: map[string][]string{"node_locations": {plan.UnresolvedPrefix + "var.zones"}}}
	ix := plan.NewIndex([]plan.Resource{regional, regionalOneZone, zonal, multiZonal, noLocation, exprZones})

	pool := func(cluster plan.Resource, values m) plan.Resource {
		return plan.Resource{
			Type:    gkeNodePool,
			Values:  values,
			Unknown: m{"node_locations": true},
			Refs:    map[string][]string{"cluster": {cluster.Address}},
		}
	}
	autoscaling := func(a m) m { return m{"autoscaling": block(a)} }

	runCases(t, checkGCP008, ix, []ruleCase{
		// Fixed size.
		{name: "fail: node_count 1, zonal cluster", r: pool(zonal, m{"node_count": float64(1)}), want: rules.Fail, msg: "node_count = 1"},
		{name: "fail: node_count 1, regional cluster pinned to one zone", r: pool(regionalOneZone, m{"node_count": float64(1)}), want: rules.Fail},
		{name: "fail: node_count 0", r: pool(regional, m{"node_count": float64(0)}), want: rules.Fail},
		{name: "fail: node_count 1, pool pinned to one zone of a regional cluster", r: plan.Resource{
			Type:   gkeNodePool,
			Values: m{"node_count": float64(1), "node_locations": []any{"europe-west1-b"}},
			Refs:   map[string][]string{"cluster": {regional.Address}},
		}, want: rules.Fail},
		{name: "pass: node_count 1 per zone, regional cluster", r: pool(regional, m{"node_count": float64(1)}), want: rules.Pass},
		{name: "pass: node_count 1 per zone, multi-zonal cluster", r: pool(multiZonal, m{"node_count": float64(1)}), want: rules.Pass},
		{name: "pass: node_count 1 per zone, pool lists two zones", r: plan.Resource{
			Type:   gkeNodePool,
			Values: m{"node_count": float64(1), "node_locations": []any{"europe-west1-b", "europe-west1-c"}},
			Refs:   map[string][]string{"cluster": {plan.UnresolvedPrefix + "var.cluster"}},
		}, want: rules.Pass},
		{name: "pass: node_count 2, zonal cluster", r: pool(zonal, m{"node_count": float64(2)}), want: rules.Pass},
		{name: "pass: node_count 3, cluster not resolvable", r: plan.Resource{
			Type: gkeNodePool, Values: m{"node_count": float64(3)},
			Refs: map[string][]string{"cluster": {plan.UnresolvedPrefix + "module.gke.name"}},
		}, want: rules.Pass},
		{name: "pass: initial_node_count 2 when node_count is absent", r: pool(zonal, m{"initial_node_count": float64(2)}), want: rules.Pass},
		{name: "skip: node_count unknown", r: plan.Resource{
			Type: gkeNodePool, Values: m{}, Unknown: m{"node_count": true},
			Refs: map[string][]string{"cluster": {zonal.Address}},
		}, want: rules.Skip, msg: "node_count"},
		{name: "skip: node_count absent, no documented default", r: pool(zonal, m{}), want: rules.Skip},

		// Autoscaling, per zone limits.
		{name: "fail: min_node_count 1, zonal cluster", r: pool(zonal, autoscaling(m{"min_node_count": float64(1), "max_node_count": float64(3)})), want: rules.Fail, msg: "autoscaling.min_node_count = 1"},
		{name: "fail: min_node_count 0", r: pool(regional, autoscaling(m{"min_node_count": float64(0), "max_node_count": float64(3)})), want: rules.Fail},
		{name: "fail: min_node_count absent, default is 0", r: pool(regional, autoscaling(m{"max_node_count": float64(3)})), want: rules.Fail},
		{name: "pass: min_node_count 1 per zone, regional cluster", r: pool(regional, autoscaling(m{"min_node_count": float64(1), "max_node_count": float64(3)})), want: rules.Pass},
		{name: "pass: min_node_count 2, zonal cluster", r: pool(zonal, autoscaling(m{"min_node_count": float64(2), "max_node_count": float64(3)})), want: rules.Pass},
		{name: "skip: min_node_count unknown", r: plan.Resource{
			Type:    gkeNodePool,
			Values:  autoscaling(m{"max_node_count": float64(3)}),
			Unknown: m{"autoscaling": block(m{"min_node_count": true})},
			Refs:    map[string][]string{"cluster": {zonal.Address}},
		}, want: rules.Skip, msg: "min_node_count"},

		// Autoscaling, total limits.
		{name: "fail: total_min_node_count 1, regional cluster", r: pool(regional, autoscaling(m{"total_min_node_count": float64(1), "total_max_node_count": float64(9)})), want: rules.Fail, msg: "total_min_node_count = 1"},
		{name: "fail: total_min_node_count absent, default is 0", r: pool(regional, autoscaling(m{"total_max_node_count": float64(9)})), want: rules.Fail},
		{name: "pass: total_min_node_count 2, zonal cluster", r: pool(zonal, autoscaling(m{"total_min_node_count": float64(2), "total_max_node_count": float64(9), "min_node_count": float64(0), "max_node_count": float64(0)})), want: rules.Pass},

		// Zone count cannot be determined.
		{name: "skip: cluster behind a module output", r: plan.Resource{
			Type: gkeNodePool, Values: m{"node_count": float64(1)}, Unknown: m{"node_locations": true},
			Refs: map[string][]string{"cluster": {plan.UnresolvedPrefix + "module.gke.name"}},
		}, want: rules.Skip, msg: "cluster"},
		{name: "skip: cluster not in the plan", r: plan.Resource{
			Type: gkeNodePool, Values: m{"node_count": float64(1), "cluster": "elsewhere"}, Unknown: m{"node_locations": true},
		}, want: rules.Skip},
		{name: "skip: cluster location unknown", r: pool(noLocation, m{"node_count": float64(1)}), want: rules.Skip, msg: "location"},
		{name: "skip: cluster node_locations from an expression", r: pool(exprZones, m{"node_count": float64(1)}), want: rules.Skip, msg: "node_locations"},
		{name: "skip: pool node_locations from an expression", r: plan.Resource{
			Type: gkeNodePool, Values: m{"node_count": float64(1)}, Unknown: m{"node_locations": true},
			Refs: map[string][]string{"cluster": {regional.Address}, "node_locations": {plan.UnresolvedPrefix + "var.zones"}},
		}, want: rules.Skip, msg: "node_locations"},

		// Literal cluster name that matches exactly one cluster in the plan.
		{name: "fail: literal cluster name, zonal", r: plan.Resource{
			Type: gkeNodePool, Values: m{"node_count": float64(1), "cluster": "zonal"}, Unknown: m{"node_locations": true},
		}, want: rules.Fail},
	})
}
