package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP011(t *testing.T) {
	vm := func(name, zone string) plan.Resource {
		r := plan.Resource{Address: "google_compute_instance." + name, Type: "google_compute_instance", Values: m{"name": name}}
		if zone != "" {
			r.Values["zone"] = zone
		}
		return r
	}
	late := vm("late", "")
	late.Unknown = m{"zone": true}
	a1, a2, a3, b1 := vm("a1", "europe-west4-a"), vm("a2", "europe-west4-a"), vm("a3", "projects/p/zones/europe-west4-a"), vm("b1", "europe-west4-b")
	noZone := vm("default", "")

	ix := func(rs ...plan.Resource) plan.Index { return plan.NewIndex(rs) }
	for _, tt := range []struct {
		name string
		r    plan.Resource
		ix   plan.Index
		want rules.Status
		msg  string
	}{
		{"fail: the only machine", a1, ix(a1), rules.Fail, "only virtual machine"},
		{"fail: three machines, one zone, one as a self link", a1, ix(a1, a2, a3), rules.Fail, "All 3 virtual machines"},
		{"pass: two zones", a1, ix(a1, a2, b1), rules.Pass, ""},
		{"pass: two zones, another machine unknown", a1, ix(a1, b1, late), rules.Pass, ""},
		{"skip: own zone unknown", late, ix(a1, late), rules.Skip, "zone"},
		{"skip: own zone absent, provider default", noZone, ix(noZone), rules.Skip, "provider configuration"},
		{"skip: another machine's zone unknown", a1, ix(a1, a2, late), rules.Skip, "1 other"},
	} {
		runCases(t, checkGCP011, tt.ix, []ruleCase{{name: tt.name, r: tt.r, want: tt.want, msg: tt.msg}})
	}
}
