package aws

import (
	"sort"
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const fixtureSecret = "FIXTURE-SECRET-do-not-print"

type fixtureResult struct {
	rule, address, message string
	status                 rules.Status
}

// scanFixture runs every AWS rule over the resources it applies to.
func scanFixture(t *testing.T, name string) (results []fixtureResult, p *plan.Plan) {
	t.Helper()
	p, err := plan.LoadFile("../../../testdata/plans/aws/" + name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	if p.Kind != "plan" {
		t.Fatalf("%s loaded as %q, want a plan", name, p.Kind)
	}
	ix := plan.NewIndex(p.Resources)
	for _, rule := range rules.All() {
		m := rule.Meta()
		if m.Provider != "aws" {
			continue
		}
		for _, typ := range m.Resources {
			for _, r := range ix.ByType(typ) {
				got := rule.Check(r, ix)
				if got.Status != rules.Pass && got.Message == "" {
					t.Errorf("%s on %s: fail and skip results need a message", m.ID, r.Address)
				}
				if strings.Contains(got.Message, fixtureSecret) {
					t.Errorf("%s on %s prints a sensitive value", m.ID, r.Address)
				}
				results = append(results, fixtureResult{m.ID, r.Address, got.Message, got.Status})
			}
		}
	}
	return results, p
}

func awsRuleIDs(t *testing.T) []string {
	t.Helper()
	var ids []string
	for _, rule := range rules.All() {
		if rule.Meta().Provider == "aws" {
			ids = append(ids, rule.Meta().ID)
		}
	}
	if len(ids) != 10 {
		t.Fatalf("%d AWS rules registered, want 10: %v", len(ids), ids)
	}
	return ids
}

// outcomes lists "RULE address" for every result with the given status.
func outcomes(results []fixtureResult, status rules.Status) []string {
	var out []string
	for _, r := range results {
		if r.status == status {
			out = append(out, r.rule+" "+r.address)
		}
	}
	sort.Strings(out)
	return out
}

func TestFixtureMixed(t *testing.T) {
	results, p := scanFixture(t, "mixed.json")

	for _, r := range p.Resources {
		if r.Address == "aws_db_instance.legacy" {
			t.Error("a resource with action delete was loaded")
		}
	}

	wantFails := []string{
		"SPOF-AWS-001 aws_db_instance.orders",
		"SPOF-AWS-002 aws_db_instance.orders",
		"SPOF-AWS-003 aws_db_instance.orders",
		"SPOF-AWS-004 module.database.aws_rds_cluster.this",
		"SPOF-AWS-005 aws_elasticache_replication_group.sessions",
		"SPOF-AWS-006 aws_nat_gateway.main",
		"SPOF-AWS-007 aws_dynamodb_table.events",
		"SPOF-AWS-008 aws_autoscaling_group.web",
		"SPOF-AWS-009 aws_s3_bucket.uploads",
		"SPOF-AWS-010 aws_vpc_endpoint.ecr",
	}
	if got := outcomes(results, rules.Fail); strings.Join(got, "\n") != strings.Join(wantFails, "\n") {
		t.Errorf("fails:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantFails, "\n"))
	}
	wantSkips := []string{
		"SPOF-AWS-001 aws_db_instance.orders_replica",
		"SPOF-AWS-002 aws_db_instance.orders_replica",
		"SPOF-AWS-007 aws_dynamodb_table.locks",
		"SPOF-AWS-008 aws_autoscaling_group.workers",
	}
	if got := outcomes(results, rules.Skip); strings.Join(got, "\n") != strings.Join(wantSkips, "\n") {
		t.Errorf("skips:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantSkips, "\n"))
	}

	failed := map[string]bool{}
	for _, r := range results {
		if r.status == rules.Fail {
			failed[r.rule] = true
		}
		if r.rule == "SPOF-AWS-006" && r.status == rules.Fail {
			want := "One NAT gateway serves private subnets in three availability zones (eu-west-1a, eu-west-1b and eu-west-1c). If eu-west-1a fails, workloads in the other two zones lose outbound access."
			if r.message != want {
				t.Errorf("NAT gateway message:\n%s\nwant:\n%s", r.message, want)
			}
		}
	}
	for _, id := range awsRuleIDs(t) {
		if !failed[id] {
			t.Errorf("%s does not fail anywhere in mixed.json", id)
		}
	}
}

func TestFixtureClean(t *testing.T) {
	results, _ := scanFixture(t, "clean.json")

	passed := map[string]bool{}
	for _, r := range results {
		switch r.status {
		case rules.Fail:
			t.Errorf("%s fails on %s in clean.json: %s", r.rule, r.address, r.message)
		case rules.Skip:
			t.Errorf("%s is skipped on %s in clean.json: %s", r.rule, r.address, r.message)
		case rules.Pass:
			passed[r.rule] = true
		}
	}
	for _, id := range awsRuleIDs(t) {
		if !passed[id] {
			t.Errorf("%s does not pass anywhere in clean.json", id)
		}
	}
}
