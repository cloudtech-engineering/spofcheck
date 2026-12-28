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

// Finding is a failed check.
type Finding struct {
	Rule     rules.Meta
	Severity rules.Severity // after config overrides
	Resource string
	Message  string
}

// Skipped is a check that could not be evaluated.
type Skipped struct {
	RuleID   string
	Resource string
	Reason   string
}

// Ignored is a failed check that the config file accepts as a known risk.
type Ignored struct {
	RuleID   string
	Resource string
	Reason   string
}

// Report is the result of a scan.
type Report struct {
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

// Run evaluates every rule against every resource it applies to.
func Run(p *plan.Plan, opt Options) *Report {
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
				rep.Skipped = append(rep.Skipped, Skipped{RuleID: meta.ID, Resource: r.Address, Reason: res.Message})
			case rules.Fail:
				if reason, ok := opt.Config.Ignored(meta.ID, r.Address); ok {
					rep.Ignored = append(rep.Ignored, Ignored{RuleID: meta.ID, Resource: r.Address, Reason: reason})
					continue
				}
				checks = append(checks, score.Check{Category: meta.Category, Severity: sev, Passed: false})
				rep.Findings = append(rep.Findings, Finding{Rule: meta, Severity: sev, Resource: r.Address, Message: res.Message})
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
	return rep
}
