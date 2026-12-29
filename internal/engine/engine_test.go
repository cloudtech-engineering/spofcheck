package engine

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/config"
	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

// testRule fails resources with bad = true, skips those with bad unknown.
func testRule(id, provider, typ string, sev rules.Severity, cat rules.Category) rules.Rule {
	return rules.Func{
		M: rules.Meta{ID: id, Title: id, Category: cat, Severity: sev, Provider: provider, Resources: []string{typ}, Rationale: "r", Remediation: "Fix it"},
		Fn: func(r rules.Resource, _ rules.Index) rules.Result {
			bad, known, _ := rules.GetBool(r, "bad")
			if !known {
				return rules.SkippedUnknown("bad")
			}
			if bad {
				return rules.Failed("%s is bad.", r.Name)
			}
			return rules.Passed()
		},
	}
}

func testPlan() *plan.Plan {
	mk := func(addr, typ, provider string, bad any) plan.Resource {
		r := plan.Resource{Address: addr, Type: typ, Name: addr, Provider: provider, Values: map[string]any{}}
		if bad == nil {
			r.Unknown = map[string]any{"bad": true}
		} else {
			r.Values["bad"] = bad
		}
		return r
	}
	return &plan.Plan{Resources: []plan.Resource{
		mk("aws_a.dev_one", "aws_a", "aws", true),
		mk("aws_a.prod", "aws_a", "aws", true),
		mk("aws_a.ok", "aws_a", "aws", false),
		mk("aws_a.later", "aws_a", "aws", nil),
		mk("aws_b.x", "aws_b", "aws", true),
		mk("google_c.x", "google_c", "google", true),
		mk("random_id.x", "random_id", "random", true),
	}}
}

func testRules() []rules.Rule {
	return []rules.Rule{
		testRule("SPOF-AWS-901", "aws", "aws_a", rules.High, rules.Redundancy),
		testRule("SPOF-AWS-902", "aws", "aws_b", rules.Low, rules.Capacity),
		testRule("SPOF-GCP-901", "google", "google_c", rules.Medium, rules.DataProtection),
	}
}

func TestRun(t *testing.T) {
	rep := Run(testPlan(), Options{Rules: testRules()})

	if rep.ResourcesScanned != 7 {
		t.Errorf("ResourcesScanned = %d, want 7", rep.ResourcesScanned)
	}
	if got := len(rep.Providers); got != 2 || rep.Providers[0] != "aws" || rep.Providers[1] != "google" {
		t.Errorf("Providers = %v, want [aws google]", rep.Providers)
	}
	var order []string
	for _, f := range rep.Findings {
		order = append(order, f.Rule.ID+" "+f.Resource)
	}
	want := []string{"SPOF-AWS-901 aws_a.dev_one", "SPOF-AWS-901 aws_a.prod", "SPOF-GCP-901 google_c.x", "SPOF-AWS-902 aws_b.x"}
	if len(order) != len(want) {
		t.Fatalf("findings = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Errorf("finding %d = %q, want %q (sorted by severity, rule, address)", i, order[i], want[i])
		}
	}
	if len(rep.Skipped) != 1 || rep.Skipped[0].Resource != "aws_a.later" || rep.Skipped[0].Reason == "" {
		t.Errorf("Skipped = %+v", rep.Skipped)
	}
	// Redundancy: one High pass, two High fails; the skip does not count.
	if got := *rep.Score.ByCategory[rules.Redundancy]; got != 33 {
		t.Errorf("redundancy score = %d, want 33", got)
	}
	if rep.Score.ByCategory[rules.ChangeSafety] != nil {
		t.Error("change safety has no checks and must be n/a")
	}
	if rep.Worst() != rules.High || rep.Count(rules.High) != 2 {
		t.Errorf("Worst = %v, Count(high) = %d", rep.Worst(), rep.Count(rules.High))
	}
}

func TestRunConfig(t *testing.T) {
	known := func(string) bool { return true }
	cfg, err := config.Parse([]byte(`
ignore:
  - rule: SPOF-AWS-901
    resource: aws_a.dev_*
    reason: Dev, accepted
severity:
  SPOF-AWS-901: low
`), known)
	if err != nil {
		t.Fatal(err)
	}
	rep := Run(testPlan(), Options{Rules: testRules(), Config: cfg})

	if len(rep.Ignored) != 1 || rep.Ignored[0].Resource != "aws_a.dev_one" || rep.Ignored[0].Reason != "Dev, accepted" {
		t.Errorf("Ignored = %+v", rep.Ignored)
	}
	for _, f := range rep.Findings {
		if f.Resource == "aws_a.dev_one" {
			t.Error("an ignored finding must not be reported")
		}
		if f.Rule.ID == "SPOF-AWS-901" && f.Severity != rules.Low {
			t.Errorf("severity override not applied: %v", f.Severity)
		}
	}
	// With the override, redundancy is one Low pass and one Low fail; the
	// ignored finding is excluded.
	if got := *rep.Score.ByCategory[rules.Redundancy]; got != 50 {
		t.Errorf("redundancy score = %d, want 50", got)
	}
	if rep.Worst() != rules.Medium {
		t.Errorf("Worst = %v, want medium", rep.Worst())
	}
}

func TestRunProviderFilter(t *testing.T) {
	rep := Run(testPlan(), Options{Rules: testRules(), Providers: []string{"google"}})
	if rep.ResourcesScanned != 1 || len(rep.Findings) != 1 || rep.Findings[0].Rule.ID != "SPOF-GCP-901" {
		t.Errorf("filtered report = %+v", rep)
	}
}

func TestRunEmpty(t *testing.T) {
	rep := Run(&plan.Plan{}, Options{Rules: testRules()})
	if rep.Findings == nil || rep.Skipped == nil || rep.Ignored == nil || rep.Providers == nil {
		t.Error("empty slices must not be nil, so JSON output has [] and not null")
	}
	if rep.Score.Overall != nil {
		t.Error("no checks means no score")
	}
}

func TestRunAll(t *testing.T) {
	rep := RunAll([]Input{
		{Stack: "prod/db", Plan: testPlan()},
		{Stack: "dev/db", Plan: testPlan()},
		{Stack: "dev/empty", Plan: &plan.Plan{}},
	}, Options{Rules: testRules()})

	if len(rep.Stacks) != 3 || rep.Stacks[0].Name != "dev/db" || rep.Stacks[2].Name != "prod/db" {
		t.Fatalf("Stacks = %+v, want three sorted by name", rep.Stacks)
	}
	if rep.ResourcesScanned != 14 || len(rep.Findings) != 8 {
		t.Errorf("%d resources, %d findings, want 14 and 8", rep.ResourcesScanned, len(rep.Findings))
	}
	// The same address in two stacks gives two findings, each with its stack,
	// grouped by stack and sorted by severity within it. Production stacks
	// come before development and test ones.
	if rep.Findings[0].Stack != "prod/db" || rep.Findings[4].Stack != "dev/db" || rep.Findings[0].Resource != rep.Findings[4].Resource ||
		rep.Findings[0].NonProd != "" || rep.Findings[4].NonProd != "dev" || rep.NonProdFindings() != 4 {
		t.Errorf("findings are not grouped by stack: %+v", rep.Findings)
	}
	db := rep.Stacks[0]
	if db.High != 2 || db.Medium != 1 || db.Low != 1 || db.Skipped != 1 || db.ResourcesScanned != 7 {
		t.Errorf("stack summary = %+v", db)
	}
	if rep.Stacks[1].Score.Overall != nil {
		t.Error("an empty stack has no score")
	}
	// Two identical stacks: the overall score equals the score of one.
	if *rep.Score.Overall != *db.Score.Overall {
		t.Errorf("overall = %d, stack = %d", *rep.Score.Overall, *db.Score.Overall)
	}

	known := func(string) bool { return true }
	cfg, err := config.Parse([]byte("ignore:\n  - rule: SPOF-AWS-901\n    stack: dev/*\n    resource: \"*\"\n    reason: Dev\n"), known)
	if err != nil {
		t.Fatal(err)
	}
	rep = RunAll([]Input{{Stack: "prod/db", Plan: testPlan()}, {Stack: "dev/db", Plan: testPlan()}}, Options{Rules: testRules(), Config: cfg})
	if len(rep.Ignored) != 2 || rep.Ignored[0].Stack != "dev/db" {
		t.Errorf("Ignored = %+v, want the two dev findings", rep.Ignored)
	}
}

func TestNonProduction(t *testing.T) {
	for stack, want := range map[string]string{
		"providers/gcp/axoniq-cloud-dev/europe-west4/gke": "dev",
		"gcp/axon-server-testing":                         "testing",
		"aws/customcluster_test/eks":                      "test",
		"aws/Dev/network":                                 "dev",
		"gcp/axoniq-devops/europe-west4/gke":              "",
		"gcp/platform/latest/contest":                     "",
		"aws/prod/eu-central-1/network":                   "",
		"":                                                "",
	} {
		if got := NonProduction(stack); got != want {
			t.Errorf("NonProduction(%q) = %q, want %q", stack, got, want)
		}
	}
}
