package gcp

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const fixtureSecret = "FIXTURE-SECRET-do-not-print"

type outcome struct {
	ruleID, address string
	result          rules.Result
}

// scanFixture runs every Google rule over the resources it applies to.
func scanFixture(t *testing.T, name string) (*plan.Plan, []outcome) {
	t.Helper()
	p, err := plan.LoadFile("../../../testdata/plans/gcp/" + name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	ix := plan.NewIndex(p.Resources)
	var out []outcome
	for _, rule := range rules.All() {
		meta := rule.Meta()
		if meta.Provider != "google" {
			continue
		}
		for _, r := range p.Resources {
			if slices.Contains(meta.Resources, r.Type) {
				out = append(out, outcome{meta.ID, r.Address, rule.Check(r, ix)})
			}
		}
	}
	return p, out
}

func gcpRuleIDs(t *testing.T) []string {
	t.Helper()
	var ids []string
	for _, rule := range rules.All() {
		if rule.Meta().Provider == "google" {
			ids = append(ids, rule.Meta().ID)
		}
	}
	if len(ids) != 12 {
		t.Fatalf("expected 12 Google rules, got %d: %v", len(ids), ids)
	}
	return ids
}

func count(outs []outcome, id string, status rules.Status) int {
	n := 0
	for _, o := range outs {
		if o.ruleID == id && o.result.Status == status {
			n++
		}
	}
	return n
}

func TestFixtureMixed(t *testing.T) {
	p, outs := scanFixture(t, "mixed.json")

	for _, id := range gcpRuleIDs(t) {
		if count(outs, id, rules.Fail) == 0 {
			t.Errorf("%s does not fail anywhere in mixed.json", id)
		}
		// SPOF-GCP-011 judges the virtual machines of a plan together, so
		// one plan cannot hold both outcomes. It passes in clean.json.
		if count(outs, id, rules.Pass) == 0 && id != "SPOF-GCP-011" {
			t.Errorf("%s does not pass anywhere in mixed.json", id)
		}
	}

	for _, r := range p.Resources {
		if r.Address == "google_redis_instance.legacy" {
			t.Error("the deleted resource google_redis_instance.legacy was loaded")
		}
	}

	// The exact outcome of every check, so a change in a rule or in the
	// fixture shows up here.
	want := map[string]rules.Status{
		"SPOF-GCP-001 google_sql_database_instance.audit":                 rules.Pass,
		"SPOF-GCP-001 google_sql_database_instance.orders":                rules.Fail,
		"SPOF-GCP-001 google_sql_database_instance.orders_replica":        rules.Skip,
		"SPOF-GCP-001 google_sql_database_instance.reporting":             rules.Pass,
		"SPOF-GCP-001 google_sql_database_instance.scratch":               rules.Skip,
		"SPOF-GCP-002 google_sql_database_instance.audit":                 rules.Pass,
		"SPOF-GCP-002 google_sql_database_instance.orders":                rules.Pass,
		"SPOF-GCP-002 google_sql_database_instance.orders_replica":        rules.Skip,
		"SPOF-GCP-002 google_sql_database_instance.reporting":             rules.Fail,
		"SPOF-GCP-002 google_sql_database_instance.scratch":               rules.Skip,
		"SPOF-GCP-003 google_sql_database_instance.audit":                 rules.Pass,
		"SPOF-GCP-003 google_sql_database_instance.orders":                rules.Fail,
		"SPOF-GCP-003 google_sql_database_instance.orders_replica":        rules.Skip,
		"SPOF-GCP-003 google_sql_database_instance.reporting":             rules.Skip,
		"SPOF-GCP-003 google_sql_database_instance.scratch":               rules.Skip,
		"SPOF-GCP-004 google_sql_database_instance.audit":                 rules.Pass,
		"SPOF-GCP-004 google_sql_database_instance.orders":                rules.Fail,
		"SPOF-GCP-004 google_sql_database_instance.orders_replica":        rules.Pass,
		"SPOF-GCP-004 google_sql_database_instance.reporting":             rules.Pass,
		"SPOF-GCP-004 google_sql_database_instance.scratch":               rules.Pass,
		"SPOF-GCP-005 google_container_cluster.edge":                      rules.Pass,
		"SPOF-GCP-005 module.gke.google_container_cluster.main":           rules.Fail,
		"SPOF-GCP-006 google_redis_instance.cache":                        rules.Fail,
		"SPOF-GCP-006 google_redis_instance.sessions":                     rules.Pass,
		"SPOF-GCP-007 google_storage_bucket.archive":                      rules.Pass,
		"SPOF-GCP-007 google_storage_bucket.logs":                         rules.Skip,
		"SPOF-GCP-007 google_storage_bucket.uploads":                      rules.Fail,
		"SPOF-GCP-008 google_compute_instance_group_manager.worker":       rules.Fail,
		"SPOF-GCP-008 google_compute_region_instance_group_manager.api":   rules.Pass,
		"SPOF-GCP-008 google_compute_region_instance_group_manager.batch": rules.Skip,
		"SPOF-GCP-008 google_compute_region_instance_group_manager.web":   rules.Fail,
		"SPOF-GCP-008 google_container_node_pool.edge":                    rules.Pass,
		"SPOF-GCP-008 module.gke.google_container_node_pool.batch":        rules.Fail,
		"SPOF-GCP-008 module.gke.google_container_node_pool.general":      rules.Pass,
		"SPOF-GCP-009 google_compute_disk.data":                           rules.Fail,
		"SPOF-GCP-009 google_compute_disk.journal":                        rules.Pass,
		"SPOF-GCP-010 google_compute_instance.bastion":                    rules.Fail,
		"SPOF-GCP-010 google_compute_instance.runner":                     rules.Pass,
		"SPOF-GCP-011 google_compute_instance.bastion":                    rules.Fail,
		"SPOF-GCP-011 google_compute_instance.runner":                     rules.Fail,
		"SPOF-GCP-012 google_container_node_pool.edge":                    rules.Fail,
		"SPOF-GCP-012 module.gke.google_container_node_pool.batch":        rules.Pass,
		"SPOF-GCP-012 module.gke.google_container_node_pool.general":      rules.Pass,
	}
	got := map[string]rules.Status{}
	for _, o := range outs {
		key := o.ruleID + " " + o.address
		got[key] = o.result.Status
		if w, ok := want[key]; !ok {
			t.Errorf("unexpected check %s", key)
		} else if o.result.Status != w {
			t.Errorf("%s: status = %v, want %v (%s)", key, o.result.Status, w, o.result.Message)
		}
	}
	for key := range want {
		if _, ok := got[key]; !ok {
			t.Errorf("missing check %s", key)
		}
	}

	for _, o := range outs {
		if o.ruleID == "SPOF-GCP-005" && o.result.Status == rules.Fail &&
			!strings.Contains(o.result.Message, "control plane is still in the single zone") {
			t.Errorf("multi-zonal cluster message does not mention the control plane: %s", o.result.Message)
		}
	}
}

func TestFixtureClean(t *testing.T) {
	_, outs := scanFixture(t, "clean.json")
	for _, o := range outs {
		if o.result.Status == rules.Fail {
			t.Errorf("%s fails on %s in clean.json: %s", o.ruleID, o.address, o.result.Message)
		}
	}
	for _, id := range gcpRuleIDs(t) {
		if count(outs, id, rules.Pass) == 0 {
			t.Errorf("%s does not pass anywhere in clean.json", id)
		}
	}
}

// No result message may carry a sensitive value, and the fixture must really
// contain one for that to mean anything.
func TestFixtureMixedLeaksNoSecret(t *testing.T) {
	p, outs := scanFixture(t, "mixed.json")
	found := false
	for _, r := range p.Resources {
		if strings.Contains(fmt.Sprint(r.Values), fixtureSecret) {
			found = true
			if marked, _ := r.Sensitive["root_password"].(bool); !marked {
				t.Errorf("%s: root_password is not marked sensitive", r.Address)
			}
		}
	}
	if !found {
		t.Fatal("mixed.json no longer contains the fake secret")
	}
	for _, o := range outs {
		if strings.Contains(o.result.Message, fixtureSecret) {
			t.Errorf("%s on %s prints the secret", o.ruleID, o.address)
		}
	}
}

// Meta text follows the tone rules of the project.
func TestMetaText(t *testing.T) {
	for _, rule := range rules.All() {
		meta := rule.Meta()
		if meta.Provider != "google" {
			continue
		}
		for _, s := range []string{meta.Title, meta.Rationale, meta.Remediation} {
			if strings.ContainsAny(s, "!\u2013\u2014") {
				t.Errorf("%s: %q breaks the tone rules", meta.ID, s)
			}
		}
		if strings.HasSuffix(meta.Remediation, ".") {
			t.Errorf("%s: remediation ends with a full stop", meta.ID)
		}
		if !strings.HasSuffix(meta.Rationale, ".") {
			t.Errorf("%s: rationale does not end with a full stop", meta.ID)
		}
		if len(meta.References) == 0 {
			t.Errorf("%s: no references", meta.ID)
		}
	}
}
