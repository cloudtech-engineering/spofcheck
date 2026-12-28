package azure

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const fixtureDir = "../../../testdata/plans/azure/"

type outcome struct {
	rule, address string
	res           rules.Result
}

func azureRules(t *testing.T) []rules.Rule {
	t.Helper()
	var out []rules.Rule
	for _, rule := range rules.All() {
		if rule.Meta().Provider == "azurerm" {
			out = append(out, rule)
		}
	}
	if len(out) != 8 {
		t.Fatalf("want 8 registered azurerm rules, got %d", len(out))
	}
	return out
}

// scan runs every Azure rule over the resources of a fixture.
func scan(t *testing.T, file string) (*plan.Plan, []outcome) {
	t.Helper()
	p, err := plan.LoadFile(fixtureDir + file)
	if err != nil {
		t.Fatalf("load %s: %v", file, err)
	}
	all := plan.NewIndex(p.Resources)
	var out []outcome
	for _, rule := range azureRules(t) {
		meta := rule.Meta()
		for _, r := range p.Resources {
			if r.Provider != "azurerm" || !slices.Contains(meta.Resources, r.Type) {
				continue
			}
			out = append(out, outcome{meta.ID, r.Address, rule.Check(r, all)})
		}
	}
	return p, out
}

func count(outs []outcome, rule string, status rules.Status) int {
	n := 0
	for _, o := range outs {
		if o.rule == rule && o.res.Status == status {
			n++
		}
	}
	return n
}

func status(t *testing.T, outs []outcome, rule, address string) rules.Status {
	t.Helper()
	for _, o := range outs {
		if o.rule == rule && o.address == address {
			return o.res.Status
		}
	}
	t.Fatalf("%s was not checked on %s", rule, address)
	return rules.Pass
}

func TestFixtureMixed(t *testing.T) {
	p, outs := scan(t, "mixed.json")

	for _, rule := range azureRules(t) {
		if id := rule.Meta().ID; count(outs, id, rules.Fail) == 0 {
			t.Errorf("%s does not fail on any resource in mixed.json", id)
		}
	}

	want := []struct {
		rule, address string
		status        rules.Status
	}{
		{"SPOF-AZ-001", "azurerm_linux_virtual_machine.bastion", rules.Fail},
		{"SPOF-AZ-001", "azurerm_linux_virtual_machine.app", rules.Pass},
		{"SPOF-AZ-001", "azurerm_windows_virtual_machine.reports", rules.Pass},
		{"SPOF-AZ-002", "azurerm_linux_virtual_machine_scale_set.web", rules.Fail},
		{"SPOF-AZ-002", "azurerm_windows_virtual_machine_scale_set.workers", rules.Skip},
		{"SPOF-AZ-003", "module.database.azurerm_postgresql_flexible_server.orders", rules.Fail},
		{"SPOF-AZ-003", "module.database.azurerm_mysql_flexible_server.catalog", rules.Pass},
		{"SPOF-AZ-004", "module.database.azurerm_postgresql_flexible_server.orders", rules.Fail},
		{"SPOF-AZ-004", "module.database.azurerm_mysql_flexible_server.catalog", rules.Pass},
		{"SPOF-AZ-005", "azurerm_storage_account.logs", rules.Fail},
		{"SPOF-AZ-005", "azurerm_storage_account.assets", rules.Pass},
		{"SPOF-AZ-006", "azurerm_storage_account.logs", rules.Fail},
		{"SPOF-AZ-006", "azurerm_storage_account.assets", rules.Skip},
		{"SPOF-AZ-007", "azurerm_key_vault.main", rules.Fail},
		{"SPOF-AZ-008", "azurerm_kubernetes_cluster.main", rules.Fail},
	}
	for _, w := range want {
		if got := status(t, outs, w.rule, w.address); got != w.status {
			t.Errorf("%s on %s: status = %v, want %v", w.rule, w.address, got, w.status)
		}
	}
	if len(outs) != len(want) {
		t.Errorf("mixed.json produced %d checks, want %d", len(outs), len(want))
	}

	// The storage account being destroyed must not be scanned.
	for _, r := range p.Resources {
		if r.Address == "azurerm_storage_account.legacy" {
			t.Error("a resource with action delete was loaded")
		}
	}

	// No message may carry the sensitive value in the fixture.
	raw, err := os.ReadFile(fixtureDir + "mixed.json")
	if err != nil {
		t.Fatal(err)
	}
	const secret = "FIXTURE-SECRET-do-not-print"
	if !strings.Contains(string(raw), secret) {
		t.Fatal("mixed.json no longer contains the fake secret")
	}
	for _, o := range outs {
		if strings.Contains(o.res.Message, secret) {
			t.Errorf("%s on %s prints a sensitive value", o.rule, o.address)
		}
	}
}

func TestFixtureClean(t *testing.T) {
	_, outs := scan(t, "clean.json")

	for _, o := range outs {
		if o.res.Status == rules.Fail {
			t.Errorf("clean.json: %s fails on %s: %s", o.rule, o.address, o.res.Message)
		}
	}
	for _, rule := range azureRules(t) {
		if id := rule.Meta().ID; count(outs, id, rules.Pass) == 0 {
			t.Errorf("%s does not pass on any resource in clean.json", id)
		}
	}
}

// TestMetaText checks the tone rules that can be checked mechanically.
func TestMetaText(t *testing.T) {
	for _, rule := range azureRules(t) {
		meta := rule.Meta()
		for _, s := range []string{meta.Title, meta.Rationale, meta.Remediation} {
			if strings.ContainsAny(s, "!\u2013\u2014") {
				t.Errorf("%s: text contains an exclamation mark or a dash: %q", meta.ID, s)
			}
		}
		if strings.HasSuffix(meta.Remediation, ".") {
			t.Errorf("%s: remediation must not end with a full stop", meta.ID)
		}
		if !strings.HasSuffix(meta.Rationale, ".") {
			t.Errorf("%s: rationale must end with a full stop", meta.ID)
		}
		if len(meta.References) == 0 {
			t.Errorf("%s: no references", meta.ID)
		}
	}
}
