package gcp

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestGCP009(t *testing.T) {
	disk := func(name, zone string) plan.Resource {
		return plan.Resource{Address: "google_compute_disk." + name, Type: "google_compute_disk", Values: m{"name": name, "zone": zone}}
	}
	attach := func(diskName, zone string) plan.Resource {
		return plan.Resource{Address: "google_compute_disk_resource_policy_attachment." + diskName, Type: "google_compute_disk_resource_policy_attachment",
			Values: m{"name": "daily", "disk": diskName, "zone": zone}}
	}
	byRef := plan.Resource{Address: "google_compute_disk_resource_policy_attachment.ref", Type: "google_compute_disk_resource_policy_attachment",
		Values: m{"name": "daily"}, Unknown: m{"disk": true}, Refs: map[string][]string{"disk": {"google_compute_disk.data"}}}
	unresolved := plan.Resource{Address: "google_compute_disk_resource_policy_attachment.var", Type: "google_compute_disk_resource_policy_attachment",
		Values: m{"name": "daily"}, Refs: map[string][]string{"disk": {plan.UnresolvedPrefix + "var.disk"}}}
	unknownDisk := plan.Resource{Address: "google_compute_disk_resource_policy_attachment.late", Type: "google_compute_disk_resource_policy_attachment",
		Values: m{"name": "daily"}, Unknown: m{"disk": true}}

	data := disk("data", "europe-west4-a")
	withPolicy := disk("data", "europe-west4-a")
	withPolicy.Values["resource_policies"] = []any{"https://www.googleapis.com/compute/v1/projects/p/regions/europe-west4/resourcePolicies/daily"}
	emptyPolicy := disk("data", "europe-west4-a")
	emptyPolicy.Values["resource_policies"] = []any{}
	newDisk := disk("data", "europe-west4-a")
	newDisk.Unknown = m{"resource_policies": true}
	newDisk.Configured = map[string]bool{"name": true, "zone": true}
	setLater := disk("data", "europe-west4-a")
	setLater.Unknown = m{"resource_policies": true}
	setLater.Configured = map[string]bool{"name": true, "resource_policies": true}

	ix := func(rs ...plan.Resource) plan.Index { return plan.NewIndex(rs) }
	for _, tt := range []struct {
		name string
		r    plan.Resource
		ix   plan.Index
		want rules.Status
	}{
		{"fail: no policy and no attachment", data, ix(data), rules.Fail},
		{"fail: absent attribute, empty list in state", emptyPolicy, ix(emptyPolicy), rules.Fail},
		{"fail: attachment is for another disk", data, ix(data, attach("other", "europe-west4-a")), rules.Fail},
		{"fail: attachment is for a disk of the same name in another zone", data, ix(data, attach("data", "europe-west4-b")), rules.Fail},
		{"fail: new disk, resource_policies computed and not written", newDisk, ix(newDisk), rules.Fail},
		{"pass: resource_policies set", withPolicy, ix(withPolicy), rules.Pass},
		{"pass: attachment by name, state input", data, ix(data, attach("data", "europe-west4-a")), rules.Pass},
		{"pass: attachment by self link", data, ix(data, attach("projects/p/zones/europe-west4-a/disks/data", "europe-west4-a")), rules.Pass},
		{"pass: attachment by reference", data, ix(data, byRef), rules.Pass},
		{"skip: resource_policies unknown and written in the configuration", setLater, ix(setLater), rules.Skip},
		{"skip: an attachment points at a variable", data, ix(data, unresolved), rules.Skip},
		{"skip: an attachment's disk is unknown", data, ix(data, unknownDisk), rules.Skip},
	} {
		runCases(t, checkGCP009, tt.ix, []ruleCase{{name: tt.name, r: tt.r, want: tt.want}})
	}
}
