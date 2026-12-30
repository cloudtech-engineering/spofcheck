// Package engine runs the rules over the resources of a plan and builds the
// report. It knows nothing about individual rules.
package engine

import (
	"sort"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/config"
	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
	"github.com/cloudtech-engineering/spofcheck/internal/score"
)

// Finding is a failed check. Stack names the input it came from when several
// files are scanned at once, and is empty otherwise.
type Finding struct {
	Stack string
	// NonProd is the word in the stack name that marks it as a development
	// test or staging environment ("dev", "test", "staging"), or empty.
	NonProd  string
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

// RuleTally counts what one rule did during a scan.
type RuleTally struct {
	Rule                             rules.Meta
	Passed, Failed, Skipped, Ignored int
}

// Evaluated is the number of resources the rule looked at.
func (t RuleTally) Evaluated() int { return t.Passed + t.Failed + t.Skipped + t.Ignored }

// TypeCount is one resource type found in the input, with the rules that
// apply to it. Rules is empty for a type no rule covers.
type TypeCount struct {
	Type     string
	Provider string
	Count    int
	Rules    []string
}

// StackSummary is the result for one input of a multi-file scan.
type StackSummary struct {
	Name             string
	NonProd          string // see Finding.NonProd
	ResourcesScanned int
	ResourcesChecked int
	Passed           int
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
	// ResourcesChecked counts the resources of a type that at least one
	// rule applies to. The rest were read and not judged.
	ResourcesChecked int
	// Checks has one entry per rule that looked at a resource, by rule ID.
	Checks []RuleTally
	// Types lists every resource type in scope, covered types first.
	Types     []TypeCount
	Providers []string
	Findings  []Finding
	Skipped   []Skipped
	Ignored   []Ignored
	Score     score.Score
	// FromCode is set when the input was Terraform code (*.tf files) and not
	// a plan or a state.
	FromCode bool
	// Input is what was read: "code", "plan" or "state", or "mixed" when a
	// scan of several inputs read more than one kind.
	Input string
	// Unread lists the module calls whose source could not be read, with
	// the stack in front for a scan of several inputs.
	Unread []string
}

// nonProdWords are the name parts that mark a development, test, QA or staging
// environment. The list is short on purpose: a word such as "sandbox" or
// "migration" means different things in different companies.
var nonProdWords = map[string]bool{
	"dev": true, "development": true, "test": true, "tests": true, "testing": true,
	"staging": true, "stage": true, "qa": true,
}

// NonProduction returns the word in a stack name that marks it as a
// development, test or staging environment, or "" when there is none. Only whole name
// parts count: "cloud-dev/gke" matches, "devops/gke" does not.
func NonProduction(stack string) string {
	parts := strings.FieldsFunc(strings.ToLower(stack), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	for _, p := range parts {
		if nonProdWords[p] {
			return p
		}
	}
	return ""
}

// NonProdFindings returns the number of findings in development, test or staging
// stacks.
func (r *Report) NonProdFindings() int {
	n := 0
	for _, f := range r.Findings {
		if f.NonProd != "" {
			n++
		}
	}
	return n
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
var supported = []string{"aws", "azurerm", "google", "kubernetes"}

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
	tallies := map[string]*RuleTally{}
	types := map[string]*TypeCount{}
	var checks []score.Check
	for _, in := range inputs {
		rep, c := run(in.Plan, in.Stack, opt)
		checks = append(checks, c...)
		passed := 0
		for _, t := range rep.Checks {
			passed += t.Passed
			sum := tallies[t.Rule.ID]
			if sum == nil {
				sum = &RuleTally{Rule: t.Rule}
				tallies[t.Rule.ID] = sum
			}
			sum.Passed += t.Passed
			sum.Failed += t.Failed
			sum.Skipped += t.Skipped
			sum.Ignored += t.Ignored
		}
		for _, tc := range rep.Types {
			sum := types[tc.Type]
			if sum == nil {
				sum = &TypeCount{Type: tc.Type, Provider: tc.Provider, Rules: tc.Rules}
				types[tc.Type] = sum
			}
			sum.Count += tc.Count
		}
		switch {
		case total.Input == "":
			total.Input = rep.Input
		case total.Input != rep.Input:
			total.Input = "mixed"
		}
		total.ResourcesChecked += rep.ResourcesChecked
		total.Stacks = append(total.Stacks, StackSummary{
			Name:             in.Stack,
			NonProd:          NonProduction(in.Stack),
			ResourcesScanned: rep.ResourcesScanned,
			ResourcesChecked: rep.ResourcesChecked,
			Passed:           passed,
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
		total.FromCode = total.FromCode || rep.FromCode
		for _, m := range rep.Unread {
			total.Unread = append(total.Unread, in.Stack+": "+m)
		}
		for _, name := range rep.Providers {
			seen[name] = true
		}
	}
	for _, name := range supported {
		if seen[name] {
			total.Providers = append(total.Providers, name)
		}
	}
	// Production first. The order within each group is kept.
	sort.SliceStable(total.Findings, func(i, j int) bool {
		return total.Findings[i].NonProd == "" && total.Findings[j].NonProd != ""
	})
	total.Score = score.Compute(checks)
	total.Checks = sortedTallies(tallies)
	total.Types = sortedTypes(types)
	return total
}

func sortedTallies(m map[string]*RuleTally) []RuleTally {
	out := make([]RuleTally, 0, len(m))
	for _, t := range m {
		if t.Evaluated() > 0 {
			out = append(out, *t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule.ID < out[j].Rule.ID })
	return out
}

// sortedTypes puts the types a rule covers first, then the most common.
func sortedTypes(m map[string]*TypeCount) []TypeCount {
	out := make([]TypeCount, 0, len(m))
	for _, t := range m {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (len(a.Rules) > 0) != (len(b.Rules) > 0) {
			return len(a.Rules) > 0
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Type < b.Type
	})
	return out
}

// codeWording rewords the reasons rules give for a skip, which speak of a
// plan, for input that was read from code.
var codeWording = strings.NewReplacer(
	"is unknown until apply", "is not a fixed value in the code",
	"unknown until apply", "not a fixed value in the code",
	"this plan", "this code",
	"from the plan", "from the code",
	"in the plan", "in the code",
)

// checkCode runs a rule on a resource read from code. A failure that rests
// on an incomplete answer from the index is not a finding, and the standard
// reason for a skip is reworded: nothing is applied here.
func checkCode(rule rules.Rule, r plan.Resource, index plan.Index, p *plan.Plan) rules.Result {
	watched, why := index.Watch(r, p.Opaque, p.OpaqueFed)
	res := rule.Check(r, watched)
	if res.Status == rules.Fail && why() != "" {
		return rules.Skipped("%s", why())
	}
	if res.Status == rules.Fail && r.CountUnknown {
		res.Message += " The code does not decide how many of this resource there are (count or for_each): the finding holds for each one that exists."
	}
	if res.Status == rules.Skip {
		res.Message = codeWording.Replace(res.Message)
	}
	return res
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
		FromCode:         p.Kind == plan.KindCode,
		Input:            p.Kind,
		Unread:           p.Opaque,
	}
	for _, name := range supported {
		if seen[name] {
			rep.Providers = append(rep.Providers, name)
		}
	}

	// Which rules apply to which resource type.
	covers := map[string][]string{}
	for _, rule := range opt.Rules {
		meta := rule.Meta()
		if !inScope(meta.Provider) {
			continue
		}
		for _, t := range meta.Resources {
			covers[t] = append(covers[t], meta.ID)
		}
	}
	types := map[string]*TypeCount{}
	for _, r := range resources {
		tc := types[r.Type]
		if tc == nil {
			ids := append([]string(nil), covers[r.Type]...)
			sort.Strings(ids)
			tc = &TypeCount{Type: r.Type, Provider: r.Provider, Rules: ids}
			types[r.Type] = tc
		}
		tc.Count++
		if len(tc.Rules) > 0 {
			rep.ResourcesChecked++
		}
	}
	rep.Types = sortedTypes(types)

	tallies := map[string]*RuleTally{}
	var checks []score.Check
	for _, rule := range opt.Rules {
		meta := rule.Meta()
		if !inScope(meta.Provider) {
			continue
		}
		tally := &RuleTally{Rule: meta}
		tallies[meta.ID] = tally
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
			var res rules.Result
			if p.Kind == plan.KindCode {
				res = checkCode(rule, r, index, p)
			} else {
				res = rule.Check(r, index)
			}
			switch res.Status {
			case rules.Pass:
				tally.Passed++
				checks = append(checks, score.Check{Category: meta.Category, Severity: sev, Passed: true})
			case rules.Skip:
				tally.Skipped++
				rep.Skipped = append(rep.Skipped, Skipped{Stack: stack, RuleID: meta.ID, Resource: r.Address, Reason: res.Message})
			case rules.Fail:
				if reason, ok := opt.Config.Ignored(meta.ID, stack, r.Address); ok {
					tally.Ignored++
					rep.Ignored = append(rep.Ignored, Ignored{Stack: stack, RuleID: meta.ID, Resource: r.Address, Reason: reason})
					continue
				}
				tally.Failed++
				checks = append(checks, score.Check{Category: meta.Category, Severity: sev, Passed: false})
				rep.Findings = append(rep.Findings, Finding{Stack: stack, NonProd: NonProduction(stack), Rule: meta, Severity: sev, Resource: r.Address, Message: res.Message})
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
	rep.Checks = sortedTallies(tallies)
	return rep, checks
}
