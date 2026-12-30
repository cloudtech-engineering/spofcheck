// Package report renders a scan result as text, JSON or Markdown.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"

	"github.com/cloudtech-engineering/spofcheck/internal/engine"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
	"github.com/cloudtech-engineering/spofcheck/internal/score"
)

// Footer is the one line that closes every human-readable report. It is the
// only place in the tool that points to the company behind it.
const Footer = "Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/"

// Formats lists the supported output formats.
var Formats = []string{"text", "json", "markdown"}

// Options control rendering.
type Options struct {
	Version string
	Color   bool // text format and recap only
	// Orange is set when the terminal has 256 colours, so medium severity
	// can be orange. On a basic terminal it is yellow.
	Orange bool
}

// paint colours s when colour is on.
func (opt Options) paint(code, s string) string {
	if !opt.Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// severityColor is the colour code of a severity: red, orange (yellow on a
// basic terminal) and cyan.
func (opt Options) severityColor(s rules.Severity) string {
	switch s {
	case rules.High:
		return "1;31"
	case rules.Medium:
		if opt.Orange {
			return "38;5;208"
		}
		return "33"
	}
	return "36"
}

// Recap writes the short account of a scan that is shown on a terminal when
// the full report goes to a file: what was read, the counts by severity, and
// the failed rules with the number of resources each one found. Its length
// grows with the number of rules that fail, not with the number of findings.
func Recap(w io.Writer, rep *engine.Report, opt Options) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", header(rep, opt))
	for _, line := range wrap(coverage(rep), textWidth) {
		fmt.Fprintf(&b, "%s\n", line)
	}
	b.WriteString("\n")

	counts := []string{}
	for _, sev := range []rules.Severity{rules.High, rules.Medium, rules.Low} {
		label := fmt.Sprintf("%d %s", rep.Count(sev), strings.ToUpper(sev.String()))
		if rep.Count(sev) > 0 {
			label = opt.paint(opt.severityColor(sev), label)
		}
		counts = append(counts, label)
	}
	line := "  " + strings.Join(counts, "   ")
	if n := len(rep.Skipped); n > 0 {
		line += "     " + plural(n, "check skipped", "checks skipped")
	}
	if n := len(rep.Ignored); n > 0 {
		line += "     " + plural(n, "finding ignored", "findings ignored")
	}
	if rep.Score.Overall != nil {
		line += fmt.Sprintf("     score %d/100", *rep.Score.Overall)
	}
	b.WriteString(line + "\n")

	type row struct {
		sev   rules.Severity
		id    string
		title string
		n     int
	}
	byRule := map[string]*row{}
	var rows []*row
	for _, f := range rep.Findings {
		key := f.Rule.ID + "/" + f.Severity.String()
		r := byRule[key]
		if r == nil {
			r = &row{sev: f.Severity, id: f.Rule.ID, title: f.Rule.Title}
			byRule[key] = r
			rows = append(rows, r)
		}
		r.n++
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].sev != rows[j].sev {
			return rows[i].sev > rows[j].sev
		}
		if rows[i].n != rows[j].n {
			return rows[i].n > rows[j].n
		}
		return rows[i].id < rows[j].id
	})
	if len(rows) > 0 {
		b.WriteString("\n")
		width := 0
		for _, r := range rows {
			if len(r.title) > width {
				width = len(r.title)
			}
		}
		for _, r := range rows {
			label := fmt.Sprintf("%-6s", strings.ToUpper(r.sev.String()))
			fmt.Fprintf(&b, "  %s  %-*s  %d\n", opt.paint(opt.severityColor(r.sev), label), width, r.title, r.n)
		}
	}
	b.WriteString("\n")
	if n := rep.NonProdFindings(); n > 0 {
		fmt.Fprintf(&b, "%d of the %s in dev, test or staging stacks.\n", n, pluralVerb(len(rep.Findings), "finding is", "findings are"))
	}
	if rep.FromCode {
		b.WriteString("This was a scan of the code. The end of the report says what a plan or state scan adds.\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// pluralVerb is plural with the count and a verb: "1 finding is", "3
// findings are".
func pluralVerb(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Render writes the report in the given format.
func Render(w io.Writer, format string, rep *engine.Report, opt Options) error {
	switch format {
	case "text":
		return renderText(w, rep, opt)
	case "json":
		return renderJSON(w, rep, opt)
	case "markdown":
		return renderMarkdown(w, rep, opt)
	}
	return fmt.Errorf("unknown format %q: use text, json or markdown", format)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func header(rep *engine.Report, opt Options) string {
	parts := []string{"spofcheck " + opt.Version}
	if rep.Stacks != nil {
		parts = append(parts, plural(len(rep.Stacks), "stack", "stacks"))
	}
	parts = append(parts, plural(rep.ResourcesScanned, "resource", "resources"))
	if len(rep.Providers) > 0 {
		parts = append(parts, strings.Join(rep.Providers, ", "))
	}
	return strings.Join(parts, " · ")
}

func summary(rep *engine.Report) string {
	s := fmt.Sprintf("%s (%d high, %d medium, %d low)", plural(len(rep.Findings), "finding", "findings"),
		rep.Count(rules.High), rep.Count(rules.Medium), rep.Count(rules.Low))
	if n := rep.NonProdFindings(); n > 0 {
		s += fmt.Sprintf(" · %d in non-production stacks", n)
	}
	if n := len(rep.Skipped); n > 0 {
		s += " · " + plural(n, "check skipped", "checks skipped")
	}
	if n := len(rep.Ignored); n > 0 {
		s += " · " + plural(n, "finding ignored", "findings ignored")
	}
	return s
}

// coverage says how much of the input the rules looked at. A scan of a large
// estate reads far more resources than it judges, and the report has to say
// so: "no findings" only speaks for the resources that were checked.
func coverage(rep *engine.Report) string {
	if rep.ResourcesScanned == 0 {
		return "The input contains no resources."
	}
	if rep.ResourcesChecked == rep.ResourcesScanned {
		return fmt.Sprintf("Checked all %s.", plural(rep.ResourcesScanned, "resource", "resources"))
	}
	rest := rep.ResourcesScanned - rep.ResourcesChecked
	verb := "are"
	if rest == 1 {
		verb = "is"
	}
	return fmt.Sprintf("Checked %d of %s. The other %d %s of a type no rule covers; `spofcheck inventory` lists them.",
		rep.ResourcesChecked, plural(rep.ResourcesScanned, "resource", "resources"), rest, verb)
}

// codeNote is what a scan of *.tf files says about itself: what it is, what
// it left undecided and why, and how to decide the rest. It is empty for a
// plan or a state.
func codeNote(rep *engine.Report) []string {
	if !rep.FromCode {
		return nil
	}
	out := []string{"Code scan: spofcheck read the *.tf files and ran nothing. It reports what the code itself fixes, using the defaults of variables and the values in terraform.tfvars and *.auto.tfvars. Values given on the command line or by a pipeline are not seen."}
	if n := len(rep.Skipped); n > 0 {
		verb := "were"
		if n == 1 {
			verb = "was"
		}
		out = append(out, fmt.Sprintf("%s %s skipped; each is listed with its reason. Where the reason is a value the code does not fix (it comes from a variable, a module, a data source or another resource), a scan of the plan or of the state decides the check. The state also shows what is deployed, not only what is written:", plural(n, "check", "checks"), verb),
			"  terraform show -json > state.json && spofcheck scan state.json")
	} else {
		out = append(out, "A scan of the state also shows what is deployed, not only what is written:",
			"  terraform show -json > state.json && spofcheck scan state.json")
	}
	if n := len(rep.Unread); n > 0 {
		verb := "were"
		if n == 1 {
			verb = "was"
		}
		out = append(out, fmt.Sprintf("%s %s not read because the source is not on disk (%s). `terraform get` downloads modules without touching the backend; run it and scan again to include them.",
			plural(n, "module", "modules"), verb, firstAndMore(rep.Unread)))
	}
	return out
}

func firstAndMore(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return fmt.Sprintf("%s and %d more", items[0], len(items)-1)
}

// stackRows splits the stacks of a multi-file scan into the ones worth a row
// (a finding, a skipped check or an ignored finding), worst first, and counts
// of the rest: those that passed every check and those nothing applied to.
func stackRows(rep *engine.Report) (rows []engine.StackSummary, clean, unchecked int) {
	for _, st := range rep.Stacks {
		switch {
		case st.High+st.Medium+st.Low+st.Skipped+st.Ignored > 0:
			rows = append(rows, st)
		case st.Passed > 0:
			clean++
		default:
			unchecked++
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.NonProd == "") != (b.NonProd == "") {
			return a.NonProd == ""
		}
		if a.High != b.High {
			return a.High > b.High
		}
		if a.Medium != b.Medium {
			return a.Medium > b.Medium
		}
		if a.Low != b.Low {
			return a.Low > b.Low
		}
		return a.Name < b.Name
	})
	return rows, clean, unchecked
}

// otherStacks describes the stacks that got no row.
func otherStacks(shown, clean, unchecked int) string {
	if clean+unchecked == 0 {
		return ""
	}
	var parts []string
	if clean > 0 {
		parts = append(parts, fmt.Sprintf("%d passed every check that applied", clean))
	}
	if unchecked > 0 {
		verb := "contain"
		if unchecked == 1 {
			verb = "contains"
		}
		parts = append(parts, fmt.Sprintf("%d %s nothing spofcheck checks", unchecked, verb))
	}
	lead := plural(clean+unchecked, "stack", "stacks")
	if shown > 0 {
		lead = plural(clean+unchecked, "other stack", "other stacks")
	}
	return lead + " with no findings: " + strings.Join(parts, ", ") + "."
}

// group is a run of findings that say the same thing about several
// resources: same stack, rule, severity and message. A real estate repeats
// itself (six disks of one module, five deployments of one chart), and one
// block with six addresses reads better than six identical blocks.
type group struct {
	engine.Finding
	Resources []string
}

func grouped(findings []engine.Finding) []group {
	var out []group
	for _, f := range findings {
		if n := len(out); n > 0 {
			last := &out[n-1]
			if last.Stack == f.Stack && last.Rule.ID == f.Rule.ID && last.Severity == f.Severity && last.Message == f.Message {
				last.Resources = append(last.Resources, f.Resource)
				continue
			}
		}
		out = append(out, group{Finding: f, Resources: []string{f.Resource}})
	}
	return out
}

// skipGroup is a run of skipped checks of one stack with the same rule and
// reason, printed once like a group of findings.
type skipGroup struct {
	engine.Skipped
	Resources []string
}

func groupedSkips(skips []engine.Skipped) []skipGroup {
	var out []skipGroup
	for _, s := range skips {
		if n := len(out); n > 0 {
			last := &out[n-1]
			if last.Stack == s.Stack && last.RuleID == s.RuleID && last.Reason == s.Reason {
				last.Resources = append(last.Resources, s.Resource)
				continue
			}
		}
		out = append(out, skipGroup{Skipped: s, Resources: []string{s.Resource}})
	}
	return out
}

// skippedFrom names the input in the heading of the skipped checks.
func skippedFrom(rep *engine.Report) string {
	switch {
	case rep.FromCode:
		return "the code"
	case rep.Stacks != nil:
		return "these files"
	}
	return "this file"
}

// nonProdNote is the "but" attached to findings in a development, test or staging
// stack: the risk is reported as it is, and the reader is told why it may be
// acceptable there.
func nonProdNote(word string) string {
	return fmt.Sprintf("But: %q in the stack name suggests a development, test or staging environment, where this may be a deliberate choice. If it is, record it under ignore in .spofcheck.yaml.", word)
}

func scoreText(p *int) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d", *p)
}

func scoreOutOf(p *int) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d/100", *p)
}

// inStack is the suffix that says which input a line belongs to.
func inStack(stack string) string {
	if stack == "" {
		return ""
	}
	return "  [" + stack + "]"
}

// fixText turns a remediation ("Set multi_az = true") into the form used
// after "Fix: ". A leading capitalised word is lowered; identifiers and
// acronyms are left alone.
func fixText(s string) string {
	r := []rune(s)
	if len(r) > 1 && unicode.IsUpper(r[0]) && unicode.IsLower(r[1]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

// wrap breaks text into lines of at most width characters, on spaces.
func wrap(text string, width int) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case len(line)+1+len(word) > width:
				lines = append(lines, line)
				line = word
			default:
				line += " " + word
			}
		}
		lines = append(lines, line)
	}
	return lines
}

const (
	indent    = "        "
	textWidth = 92
)

func renderText(w io.Writer, rep *engine.Report, opt Options) error {
	var b strings.Builder
	paint := opt.paint
	sevColor := map[rules.Severity]string{}
	for _, sev := range []rules.Severity{rules.High, rules.Medium, rules.Low} {
		sevColor[sev] = opt.severityColor(sev)
	}

	fmt.Fprintf(&b, "%s\n", header(rep, opt))
	for _, line := range wrap(coverage(rep), textWidth) {
		fmt.Fprintf(&b, "%s\n", line)
	}
	b.WriteString("\n")

	if len(rep.Findings) == 0 {
		b.WriteString("No findings.\n\n")
	}
	stacks := map[string]engine.StackSummary{}
	for _, st := range rep.Stacks {
		stacks[st.Name] = st
	}
	current := ""
	for i, f := range grouped(rep.Findings) {
		if rep.Stacks != nil && (i == 0 || f.Stack != current) {
			current = f.Stack
			st := stacks[f.Stack]
			title := fmt.Sprintf("%s  (%s, score %s)", f.Stack, plural(st.ResourcesScanned, "resource", "resources"), scoreOutOf(st.Score.Overall))
			fmt.Fprintf(&b, "%s\n%s\n", paint("1", title), strings.Repeat("-", len(title)))
			if f.NonProd != "" {
				for _, line := range wrap(nonProdNote(f.NonProd), textWidth) {
					fmt.Fprintf(&b, "%s\n", line)
				}
			}
			b.WriteString("\n")
		}
		label := fmt.Sprintf("%-8s", strings.ToUpper(f.Severity.String()))
		if len(f.Resources) == 1 {
			fmt.Fprintf(&b, "%s%-13s %s\n", paint(sevColor[f.Severity], label), f.Rule.ID, f.Resource)
		} else {
			fmt.Fprintf(&b, "%s%-13s %d resources, the same finding for each:\n", paint(sevColor[f.Severity], label), f.Rule.ID, len(f.Resources))
			for _, addr := range f.Resources {
				fmt.Fprintf(&b, "%s  %s\n", indent, addr)
			}
		}
		for _, line := range wrap(f.Message, textWidth) {
			fmt.Fprintf(&b, "%s%s\n", indent, line)
		}
		for i, line := range wrap("Fix: "+fixText(f.Rule.Remediation), textWidth) {
			if i > 0 {
				line = "     " + line
			}
			fmt.Fprintf(&b, "%s%s\n", indent, line)
		}
		b.WriteString("\n")
	}

	if len(rep.Ignored) > 0 {
		b.WriteString("Ignored (accepted in the config file):\n")
		for _, ig := range rep.Ignored {
			fmt.Fprintf(&b, "  %-13s %s%s\n", ig.RuleID, ig.Resource, inStack(ig.Stack))
			for _, line := range wrap("Reason: "+ig.Reason, textWidth) {
				fmt.Fprintf(&b, "%s%s\n", indent, line)
			}
		}
		b.WriteString("\n")
	}

	if len(rep.Skipped) > 0 {
		fmt.Fprintf(&b, "Skipped (could not be decided from %s):\n", skippedFrom(rep))
		for _, s := range groupedSkips(rep.Skipped) {
			if len(s.Resources) == 1 {
				fmt.Fprintf(&b, "  %-13s %s%s\n", s.RuleID, s.Resource, inStack(s.Stack))
			} else {
				fmt.Fprintf(&b, "  %-13s %d resources, the same reason for each:%s\n", s.RuleID, len(s.Resources), inStack(s.Stack))
				for _, addr := range s.Resources {
					fmt.Fprintf(&b, "%s  %s\n", indent, addr)
				}
			}
			for _, line := range wrap(s.Reason, textWidth) {
				fmt.Fprintf(&b, "%s%s\n", indent, line)
			}
		}
		b.WriteString("\n")
	}

	if len(rep.Checks) > 0 {
		b.WriteString("What was checked:\n  RULE           PASSED  FAILED  SKIPPED  CHECK\n")
		for _, c := range rep.Checks {
			fmt.Fprintf(&b, "  %-13s  %6d  %6d  %7d  %s\n", c.Rule.ID, c.Passed, c.Failed+c.Ignored, c.Skipped, c.Rule.Title)
		}
		b.WriteString("\n")
	}

	if rep.Stacks != nil {
		rows, clean, unchecked := stackRows(rep)
		if len(rows) > 0 {
			b.WriteString("Stacks with findings or skipped checks:\n  SCORE  HIGH  MEDIUM  LOW  SKIPPED  STACK\n")
			for _, st := range rows {
				name := st.Name
				if st.NonProd != "" {
					name += "  (non-production)"
				}
				fmt.Fprintf(&b, "  %5s  %4d  %6d  %3d  %7d  %s\n", scoreText(st.Score.Overall), st.High, st.Medium, st.Low, st.Skipped, name)
			}
		}
		if other := otherStacks(len(rows), clean, unchecked); other != "" {
			for _, line := range wrap(other, textWidth) {
				fmt.Fprintf(&b, "%s\n", line)
			}
		}
		b.WriteString("\n")
	}

	if rep.Score.Overall != nil {
		fmt.Fprintf(&b, "Resilience score: %d/100\n", *rep.Score.Overall)
		cats := rules.Categories
		for i := 0; i+1 < len(cats); i += 2 {
			fmt.Fprintf(&b, "  %-16s %-4s %-16s %s\n",
				cats[i].Label(), scoreText(rep.Score.ByCategory[cats[i]]),
				cats[i+1].Label(), scoreText(rep.Score.ByCategory[cats[i+1]]))
		}
	} else {
		b.WriteString("Resilience score: n/a (no checks applied)\n")
	}
	fmt.Fprintf(&b, "\n%s\n", summary(rep))
	if note := codeNote(rep); len(note) > 0 {
		b.WriteString("\n")
		for _, para := range note {
			if strings.HasPrefix(para, "  ") {
				fmt.Fprintf(&b, "  %s\n", para)
				continue
			}
			for _, line := range wrap(para, textWidth) {
				fmt.Fprintf(&b, "%s\n", line)
			}
		}
	}
	fmt.Fprintf(&b, "\n%s\n", Footer)

	// Trailing spaces from the padded columns are noise in diffs.
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n"))
	return err
}

// JSON schema v1. This is a public contract: add fields, never rename or
// remove them without raising schema_version.
type jsonReport struct {
	SchemaVersion int      `json:"schema_version"`
	Tool          jsonTool `json:"tool"`
	// Input is what was scanned: "code", "plan", "state" or "mixed".
	Input    string        `json:"input"`
	Summary  jsonSummary   `json:"summary"`
	Stacks   []jsonStack   `json:"stacks,omitempty"`
	Findings []jsonFinding `json:"findings"`
	Skipped  []jsonSkipped `json:"skipped"`
	Ignored  []jsonIgnored `json:"ignored"`
	// UnreadModules lists the module calls a code scan could not read.
	UnreadModules []string `json:"unread_modules,omitempty"`
}

// jsonStack is one input of a multi-file scan. The stacks array is only
// present when several files were scanned.
type jsonStack struct {
	Name             string         `json:"name"`
	NonProduction    bool           `json:"non_production,omitempty"`
	ResourcesScanned int            `json:"resources_scanned"`
	Findings         jsonCounts     `json:"findings"`
	Skipped          int            `json:"skipped"`
	Ignored          int            `json:"ignored"`
	Score            map[string]any `json:"score"`
}

type jsonTool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type jsonSummary struct {
	ResourcesScanned int        `json:"resources_scanned"`
	Providers        []string   `json:"providers"`
	Findings         jsonCounts `json:"findings"`
	// NonProductionFindings is how many of the findings are in stacks named
	// as development, test or staging environments.
	NonProductionFindings int            `json:"non_production_findings"`
	Skipped               int            `json:"skipped"`
	Ignored               int            `json:"ignored"`
	Score                 map[string]any `json:"score"`
}

type jsonCounts struct {
	High   int `json:"high"`
	Medium int `json:"medium"`
	Low    int `json:"low"`
}

type jsonFinding struct {
	Stack string `json:"stack,omitempty"`
	// NonProduction is set when the stack is named as a development, test
	// or staging environment.
	NonProduction bool     `json:"non_production,omitempty"`
	RuleID        string   `json:"rule_id"`
	Severity      string   `json:"severity"`
	Category      string   `json:"category"`
	Provider      string   `json:"provider"`
	Resource      string   `json:"resource"`
	Message       string   `json:"message"`
	Remediation   string   `json:"remediation"`
	References    []string `json:"references"`
}

type jsonSkipped struct {
	Stack    string `json:"stack,omitempty"`
	RuleID   string `json:"rule_id"`
	Resource string `json:"resource"`
	Reason   string `json:"reason"`
}

type jsonIgnored struct {
	Stack    string `json:"stack,omitempty"`
	RuleID   string `json:"rule_id"`
	Resource string `json:"resource"`
	Reason   string `json:"reason"`
}

func scoreMap(sc score.Score) map[string]any {
	of := func(p *int) any {
		if p == nil {
			return nil
		}
		return *p
	}
	m := map[string]any{"overall": of(sc.Overall)}
	for _, cat := range rules.Categories {
		m[string(cat)] = of(sc.ByCategory[cat])
	}
	return m
}

func renderJSON(w io.Writer, rep *engine.Report, opt Options) error {
	out := jsonReport{
		SchemaVersion: 1,
		Tool:          jsonTool{Name: "spofcheck", Version: opt.Version},
		Input:         rep.Input,
		UnreadModules: rep.Unread,
		Summary: jsonSummary{
			ResourcesScanned:      rep.ResourcesScanned,
			Providers:             rep.Providers,
			Findings:              jsonCounts{High: rep.Count(rules.High), Medium: rep.Count(rules.Medium), Low: rep.Count(rules.Low)},
			NonProductionFindings: rep.NonProdFindings(),
			Skipped:               len(rep.Skipped),
			Ignored:               len(rep.Ignored),
			Score:                 scoreMap(rep.Score),
		},
		Findings: []jsonFinding{},
		Skipped:  []jsonSkipped{},
		Ignored:  []jsonIgnored{},
	}
	if out.Summary.Providers == nil {
		out.Summary.Providers = []string{}
	}
	for _, st := range rep.Stacks {
		out.Stacks = append(out.Stacks, jsonStack{
			Name: st.Name, NonProduction: st.NonProd != "", ResourcesScanned: st.ResourcesScanned,
			Findings: jsonCounts{High: st.High, Medium: st.Medium, Low: st.Low},
			Skipped:  st.Skipped, Ignored: st.Ignored, Score: scoreMap(st.Score),
		})
	}
	for _, f := range rep.Findings {
		refs := f.Rule.References
		if refs == nil {
			refs = []string{}
		}
		out.Findings = append(out.Findings, jsonFinding{
			Stack: f.Stack, NonProduction: f.NonProd != "", RuleID: f.Rule.ID, Severity: f.Severity.String(), Category: string(f.Rule.Category), Provider: f.Rule.Provider,
			Resource: f.Resource, Message: f.Message, Remediation: f.Rule.Remediation, References: refs,
		})
	}
	for _, s := range rep.Skipped {
		out.Skipped = append(out.Skipped, jsonSkipped(s))
	}
	for _, ig := range rep.Ignored {
		out.Ignored = append(out.Ignored, jsonIgnored(ig))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

// mdEscape keeps table cells intact.
func mdEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
}

func renderMarkdown(w io.Writer, rep *engine.Report, opt Options) error {
	var b strings.Builder
	b.WriteString("## spofcheck report\n\n")
	fmt.Fprintf(&b, "%s\n\n", header(rep, opt))
	fmt.Fprintf(&b, "**%s**\n\n%s\n\n", summary(rep), coverage(rep))

	if len(rep.Findings) == 0 {
		b.WriteString("No findings.\n\n")
	} else {
		multi := rep.Stacks != nil
		table := func(findings []engine.Finding) {
			if multi {
				b.WriteString("| Stack | Severity | Rule | Resource | What is wrong | Fix |\n|---|---|---|---|---|---|\n")
			} else {
				b.WriteString("| Severity | Rule | Resource | What is wrong | Fix |\n|---|---|---|---|---|\n")
			}
			for _, f := range grouped(findings) {
				if multi {
					fmt.Fprintf(&b, "| %s ", mdEscape(f.Stack))
				}
				cells := make([]string, len(f.Resources))
				for i, addr := range f.Resources {
					cells[i] = "`" + mdEscape(addr) + "`"
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
					strings.ToUpper(f.Severity.String()), f.Rule.ID, strings.Join(cells, "<br>"), mdEscape(f.Message), mdEscape(f.Rule.Remediation))
			}
			b.WriteString("\n")
		}
		// Findings are sorted with production first.
		split := len(rep.Findings) - rep.NonProdFindings()
		if split > 0 {
			table(rep.Findings[:split])
		}
		if split < len(rep.Findings) {
			b.WriteString("### Findings in non-production stacks\n\nThese stacks have \"dev\", \"test\" or \"staging\" in their name. The risks are real, but in a development, test or staging environment they may be a deliberate choice. If they are, record them under `ignore` in `.spofcheck.yaml`.\n\n")
			table(rep.Findings[split:])
		}
	}

	if len(rep.Checks) > 0 {
		b.WriteString("### What was checked\n\n| Rule | Check | Passed | Failed | Skipped |\n|---|---|---|---|---|\n")
		for _, c := range rep.Checks {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %d |\n", c.Rule.ID, mdEscape(c.Rule.Title), c.Passed, c.Failed+c.Ignored, c.Skipped)
		}
		b.WriteString("\n")
	}

	b.WriteString("### Resilience score\n\n")
	if rep.Score.Overall == nil {
		b.WriteString("n/a (no checks applied)\n\n")
	} else {
		b.WriteString("| Overall |")
		for _, cat := range rules.Categories {
			fmt.Fprintf(&b, " %s |", cat.Label())
		}
		b.WriteString("\n|---|---|---|---|---|\n")
		fmt.Fprintf(&b, "| **%d/100** |", *rep.Score.Overall)
		for _, cat := range rules.Categories {
			fmt.Fprintf(&b, " %s |", scoreText(rep.Score.ByCategory[cat]))
		}
		b.WriteString("\n\n")
	}

	if rep.Stacks != nil {
		rows, clean, unchecked := stackRows(rep)
		b.WriteString("### Stacks\n\n")
		if len(rows) > 0 {
			b.WriteString("| Stack | Score | High | Medium | Low | Skipped |\n|---|---|---|---|---|---|\n")
			for _, st := range rows {
				name := mdEscape(st.Name)
				if st.NonProd != "" {
					name += " (non-production)"
				}
				fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %d |\n", name, scoreText(st.Score.Overall), st.High, st.Medium, st.Low, st.Skipped)
			}
			b.WriteString("\n")
		}
		if other := otherStacks(len(rows), clean, unchecked); other != "" {
			b.WriteString(other + "\n\n")
		}
	}

	if len(rep.Ignored) > 0 {
		b.WriteString("### Ignored\n\nAccepted in the config file. They do not count towards the score.\n\n| Rule | Resource | Reason |\n|---|---|---|\n")
		for _, ig := range rep.Ignored {
			fmt.Fprintf(&b, "| %s | `%s`%s | %s |\n", ig.RuleID, ig.Resource, mdEscape(inStack(ig.Stack)), mdEscape(ig.Reason))
		}
		b.WriteString("\n")
	}
	if len(rep.Skipped) > 0 {
		fmt.Fprintf(&b, "### Skipped\n\nChecks that could not be decided from %s.\n\n| Rule | Resource | Reason |\n|---|---|---|\n", skippedFrom(rep))
		for _, s := range groupedSkips(rep.Skipped) {
			fmt.Fprintf(&b, "| %s | `%s`%s | %s |\n", s.RuleID, strings.Join(s.Resources, "`<br>`"), mdEscape(inStack(s.Stack)), mdEscape(s.Reason))
		}
		b.WriteString("\n")
	}
	if note := codeNote(rep); len(note) > 0 {
		b.WriteString("### Code scan\n\n")
		for _, para := range note {
			if strings.HasPrefix(para, "  ") {
				fmt.Fprintf(&b, "```\n%s\n```\n\n", strings.TrimSpace(para))
				continue
			}
			fmt.Fprintf(&b, "%s\n\n", strings.TrimPrefix(para, "Code scan: "))
		}
	}
	fmt.Fprintf(&b, "---\n%s\n", Footer)
	_, err := io.WriteString(w, b.String())
	return err
}
