// Package engine runs the rules over the resources of a plan and builds the
// report. It knows nothing about individual rules.
package engine

import (
	"sort"

	"github.com/cloudtech-engineering/spofcheck/internal/config"
	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
	"github.com/cloudtech-engineering/spofcheck/internal/score"
)

// Finding is a failed check. Stack names the input it came from when several
// files are scanned at once, and is empty otherwise.
type Finding struct {
	Stack    string
	Rule     rules.Meta
	Severity rules.Severity // after config overrides
	Resource string
	Message  string
}

// Skipped is a check that could not be evaluated.
type Skipped struct {
	Stack    string
	RuleID   string
	Resource string
	Reason   string
}

// Ignored is a failed check that the config file accepts as a known risk.
type Ignored struct {
	Stack    string
	RuleID   string
	Resource string
	Reason   string
}

// StackSummary is the result for one input of a multi-file scan.
type StackSummary struct {
	Name             string
	ResourcesScanned int
	High, Medium     int
	Low              int
	Skipped, Ignored int
	Score            score.Score
}

// Input is one file to scan. Stack is its name in the report.
type Input struct {
	Stack string
	Plan  *plan.Plan
}

// Report is the result of a scan.
type Report struct {
	// Stacks has one entry per input, sorted by name. It is nil for a scan
	// of a single file.
	Stacks           []StackSummary
	ResourcesScanned int
	Providers        []string
	Findings         []Finding
	Skipped          []Skipped
	Ignored          []Ignored
	Score            score.Score
}

// Count returns the number of findings with this severity.
func (r *Report) Count(s rules.Severity) int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == s {
			n++
		}
	}
	return n
}

// Worst returns the highest severity among the findings, or 0 if none.
func (r *Report) Worst() rules.Severity {
	var worst rules.Severity
	for _, f := range r.Findings {
		if f.Severity > worst {
			worst = f.Severity
		}
	}
	return worst
}

// Options control a scan.
type Options struct {
	Rules     []rules.Rule
	Config    *config.Config // may be nil
	Providers []string       // limit to these providers; empty means all
}

// supported lists the providers spofcheck has rules for, in report order.
var supported = []string{"aws", "azurerm", "google"}

// Run scans a single plan or state.
func Run(p *plan.Plan, opt Options) *Report {
	rep, _ := run(p, "", opt)
	return rep
}

// RunAll scans several inputs and merges them into one report. Each input is
// evaluated on its own: a rule never relates resources of different inputs,
// because their addresses are only unique within one state.
func RunAll(inputs []Input, opt Options) *Report {
	sort.SliceStable(inputs, func(i, j int) bool { return inputs[i].Stack < inputs[j].Stack })
	total := &Report{
		Stacks:    []StackSummary{},
		Providers: []string{},
		Findings:  []Finding{},
		Skipped:   []Skipped{},
		Ignored:   []Ignored{},
	}
	seen := map[string]bool{}
	var checks []score.Check
	for _, in := range inputs {
		rep, c := run(in.Plan, in.Stack, opt)
		checks = append(checks, c...)
		total.Stacks = append(total.Stacks, StackSummary{
			Name:             in.Stack,
			ResourcesScanned: rep.ResourcesScanned,
			High:             rep.Count(rules.High),
			Medium:           rep.Count(rules.Medium),
			Low:              rep.Count(rules.Low),
			Skipped:          len(rep.Skipped),
			Ignored:          len(rep.Ignored),
			Score:            rep.Score,
		})
		total.ResourcesScanned += rep.ResourcesScanned
		total.Findings = append(total.Findings, rep.Findings...)
		total.Skipped = append(total.Skipped, rep.Skipped...)
		total.Ignored = append(total.Ignored, rep.Ignored...)
		for _, name := range rep.Providers {
			seen[name] = true
		}
	}
	for _, name := range supported {
		if seen[name] {
			total.Providers = append(total.Providers, name)
		}
	}
	total.Score = score.Compute(checks)
	return total
}

// run evaluates every rule against every resource it applies to.
func run(p *plan.Plan, stack string, opt Options) (*Report, []score.Check) {
	only := map[string]bool{}
	for _, name := range opt.Providers {
		only[name] = true
	}
	inScope := func(provider string) bool { return len(only) == 0 || only[provider] }

	var resources []plan.Resource
	seen := map[string]bool{}
	for _, r := range p.Resources {
		if !inScope(r.Provider) {
			continue
		}
		resources = append(resources, r)
		seen[r.Provider] = true
	}
	// Cross-resource rules see the whole plan, not only the filtered part.
	index := plan.NewIndex(p.Resources)

	rep := &Report{
		ResourcesScanned: len(resources),
		Providers:        []string{},
		Findings:         []Finding{},
		Skipped:          []Skipped{},
		Ignored:          []Ignored{},
	}
	for _, name := range supported {
		if seen[name] {
			rep.Providers = append(rep.Providers, name)
		}
	}

	var checks []score.Check
	for _, rule := range opt.Rules {
		meta := rule.Meta()
		if !inScope(meta.Provider) {
			continue
		}
		applies := map[string]bool{}
		for _, t := range meta.Resources {
			applies[t] = true
		}
		sev := meta.Severity
		if s, ok := opt.Config.SeverityFor(meta.ID); ok {
			sev = s
		}
		for _, r := range resources {
			if !applies[r.Type] {
				continue
			}
			res := rule.Check(r, index)
			switch res.Status {
			case rules.Pass:
				checks = append(checks, score.Check{Category: meta.Category, Severity: sev, Passed: true})
			case rules.Skip:
				rep.Skipped = append(rep.Skipped, Skipped{Stack: stack, RuleID: meta.ID, Resource: r.Address, Reason: res.Message})
			case rules.Fail:
				if reason, ok := opt.Config.Ignored(meta.ID, stack, r.Address); ok {
					rep.Ignored = append(rep.Ignored, Ignored{Stack: stack, RuleID: meta.ID, Resource: r.Address, Reason: reason})
					continue
				}
				checks = append(checks, score.Check{Category: meta.Category, Severity: sev, Passed: false})
				rep.Findings = append(rep.Findings, Finding{Stack: stack, Rule: meta, Severity: sev, Resource: r.Address, Message: res.Message})
			}
		}
	}

	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if a.Severity != b.Severity {
			return a.Severity > b.Severity
		}
		if a.Rule.ID != b.Rule.ID {
			return a.Rule.ID < b.Rule.ID
		}
		return a.Resource < b.Resource
	})
	sort.SliceStable(rep.Skipped, func(i, j int) bool {
		a, b := rep.Skipped[i], rep.Skipped[j]
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		return a.Resource < b.Resource
	})
	sort.SliceStable(rep.Ignored, func(i, j int) bool {
		a, b := rep.Ignored[i], rep.Ignored[j]
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		return a.Resource < b.Resource
	})
	rep.Score = score.Compute(checks)
	return rep, checks
}
