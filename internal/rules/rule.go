// Package rules defines what a rule is, keeps the registry of all rules and
// provides the helpers rules use to read attributes safely.
package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
)

// Resource and Index are the types rules work with.
type (
	Resource = plan.Resource
	Index    = plan.Index
)

// Category groups rules by the question they answer.
type Category string

const (
	Redundancy     Category = "redundancy"
	DataProtection Category = "data_protection"
	ChangeSafety   Category = "change_safety"
	Capacity       Category = "capacity"
)

// Categories lists every category in report order.
var Categories = []Category{Redundancy, DataProtection, ChangeSafety, Capacity}

// Label is the category name shown to people.
func (c Category) Label() string {
	switch c {
	case Redundancy:
		return "Redundancy"
	case DataProtection:
		return "Data protection"
	case ChangeSafety:
		return "Change safety"
	case Capacity:
		return "Capacity"
	}
	return string(c)
}

// Severity says how bad a failed check is.
type Severity int

const (
	Low Severity = iota + 1
	Medium
	High
)

func (s Severity) String() string {
	switch s {
	case High:
		return "high"
	case Medium:
		return "medium"
	case Low:
		return "low"
	}
	return "unknown"
}

// Weight is the severity's weight in the resilience score.
func (s Severity) Weight() int {
	switch s {
	case High:
		return 5
	case Medium:
		return 3
	case Low:
		return 1
	}
	return 0
}

// ParseSeverity reads "low", "medium" or "high".
func ParseSeverity(s string) (Severity, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low":
		return Low, nil
	case "medium":
		return Medium, nil
	case "high":
		return High, nil
	}
	return 0, fmt.Errorf("unknown severity %q: use low, medium or high", s)
}

// Status is the outcome of one check on one resource.
type Status int

const (
	Pass Status = iota
	Fail
	Skip
)

// Meta describes a rule.
type Meta struct {
	ID          string // SPOF-AWS-001; never reuse or renumber an ID
	Title       string
	Category    Category
	Severity    Severity
	Provider    string   // aws | azurerm | google
	Resources   []string // resource types this rule applies to
	Rationale   string   // what breaks, in one or two sentences, plain language
	Remediation string   // the concrete change to make
	References  []string // official provider docs or well-architected links
}

// Result is the outcome of a check. Message is required for Fail and Skip.
type Result struct {
	Status  Status
	Message string
}

// Passed, Failed and Skipped build results.
func Passed() Result { return Result{Status: Pass} }

func Failed(format string, a ...any) Result {
	return Result{Status: Fail, Message: fmt.Sprintf(format, a...)}
}

func Skipped(format string, a ...any) Result {
	return Result{Status: Skip, Message: fmt.Sprintf(format, a...)}
}

// SkippedUnknown is the standard result for a value only known after apply.
func SkippedUnknown(attr string) Result {
	return Skipped("%s is unknown until apply", attr)
}

// Rule is one reliability check.
type Rule interface {
	Meta() Meta
	Check(r Resource, all Index) Result
}

// Func adapts a Meta and a function into a Rule.
type Func struct {
	M  Meta
	Fn func(r Resource, all Index) Result
}

func (f Func) Meta() Meta                         { return f.M }
func (f Func) Check(r Resource, all Index) Result { return f.Fn(r, all) }

var registry = map[string]Rule{}

// Register adds a rule. It is called from init() in the rule packages and
// panics on a programming error, so a broken rule cannot ship.
func Register(r Rule) {
	m := r.Meta()
	switch {
	case m.ID == "":
		panic("rules: rule without an ID")
	case registry[m.ID] != nil:
		panic("rules: duplicate rule ID " + m.ID)
	case m.Title == "" || m.Rationale == "" || m.Remediation == "":
		panic("rules: " + m.ID + " needs a title, a rationale and a remediation")
	case m.Severity.Weight() == 0 || m.Category.Label() == string(m.Category):
		panic("rules: " + m.ID + " needs a valid severity and category")
	case len(m.Resources) == 0 || m.Provider == "":
		panic("rules: " + m.ID + " needs a provider and at least one resource type")
	}
	registry[m.ID] = r
}

// All returns every registered rule, sorted by ID.
func All() []Rule {
	out := make([]Rule, 0, len(registry))
	for _, r := range registry {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Meta().ID < out[j].Meta().ID })
	return out
}

// Get returns the rule with this ID, ignoring case.
func Get(id string) (Rule, bool) {
	r, ok := registry[strings.ToUpper(strings.TrimSpace(id))]
	return r, ok
}
