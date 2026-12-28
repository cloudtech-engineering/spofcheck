// Package report renders a scan result as text, JSON or Markdown.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/cloudtech-engineering/spofcheck/internal/engine"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

// Footer is the one line that closes every human-readable report. It is the
// only place in the tool that points to the company behind it.
const Footer = "Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/"

// Formats lists the supported output formats.
var Formats = []string{"text", "json", "markdown"}

// Options control rendering.
type Options struct {
	Version string
	Color   bool // text format only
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
	parts := []string{"spofcheck " + opt.Version, plural(rep.ResourcesScanned, "resource", "resources")}
	if len(rep.Providers) > 0 {
		parts = append(parts, strings.Join(rep.Providers, ", "))
	}
	return strings.Join(parts, " · ")
}

func summary(rep *engine.Report) string {
	s := fmt.Sprintf("%s (%d high, %d medium, %d low)", plural(len(rep.Findings), "finding", "findings"),
		rep.Count(rules.High), rep.Count(rules.Medium), rep.Count(rules.Low))
	if n := len(rep.Skipped); n > 0 {
		s += " · " + plural(n, "check skipped", "checks skipped")
	}
	if n := len(rep.Ignored); n > 0 {
		s += " · " + plural(n, "finding ignored", "findings ignored")
	}
	return s
}

func scoreText(p *int) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d", *p)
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
	paint := func(code, s string) string {
		if !opt.Color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	sevColor := map[rules.Severity]string{rules.High: "1;31", rules.Medium: "33", rules.Low: "36"}

	fmt.Fprintf(&b, "%s\n\n", header(rep, opt))

	if len(rep.Findings) == 0 {
		b.WriteString("No findings.\n\n")
	}
	for _, f := range rep.Findings {
		label := fmt.Sprintf("%-8s", strings.ToUpper(f.Severity.String()))
		fmt.Fprintf(&b, "%s%-13s %s\n", paint(sevColor[f.Severity], label), f.Rule.ID, f.Resource)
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
			fmt.Fprintf(&b, "  %-13s %s\n", ig.RuleID, ig.Resource)
			for _, line := range wrap("Reason: "+ig.Reason, textWidth) {
				fmt.Fprintf(&b, "%s%s\n", indent, line)
			}
		}
		b.WriteString("\n")
	}

	if len(rep.Skipped) > 0 {
		b.WriteString("Skipped (could not be decided from this file):\n")
		for _, s := range rep.Skipped {
			fmt.Fprintf(&b, "  %-13s %s\n", s.RuleID, s.Resource)
			for _, line := range wrap(s.Reason, textWidth) {
				fmt.Fprintf(&b, "%s%s\n", indent, line)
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
		b.WriteString("Resilience score: n/a (no checks applied to this file)\n")
	}
	fmt.Fprintf(&b, "\n%s\n\n%s\n", summary(rep), Footer)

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
	SchemaVersion int           `json:"schema_version"`
	Tool          jsonTool      `json:"tool"`
	Summary       jsonSummary   `json:"summary"`
	Findings      []jsonFinding `json:"findings"`
	Skipped       []jsonSkipped `json:"skipped"`
	Ignored       []jsonIgnored `json:"ignored"`
}

type jsonTool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type jsonSummary struct {
	ResourcesScanned int            `json:"resources_scanned"`
	Providers        []string       `json:"providers"`
	Findings         jsonCounts     `json:"findings"`
	Skipped          int            `json:"skipped"`
	Ignored          int            `json:"ignored"`
	Score            map[string]any `json:"score"`
}

type jsonCounts struct {
	High   int `json:"high"`
	Medium int `json:"medium"`
	Low    int `json:"low"`
}

type jsonFinding struct {
	RuleID      string   `json:"rule_id"`
	Severity    string   `json:"severity"`
	Category    string   `json:"category"`
	Provider    string   `json:"provider"`
	Resource    string   `json:"resource"`
	Message     string   `json:"message"`
	Remediation string   `json:"remediation"`
	References  []string `json:"references"`
}

type jsonSkipped struct {
	RuleID   string `json:"rule_id"`
	Resource string `json:"resource"`
	Reason   string `json:"reason"`
}

type jsonIgnored struct {
	RuleID   string `json:"rule_id"`
	Resource string `json:"resource"`
	Reason   string `json:"reason"`
}

func renderJSON(w io.Writer, rep *engine.Report, opt Options) error {
	scoreOf := func(p *int) any {
		if p == nil {
			return nil
		}
		return *p
	}
	out := jsonReport{
		SchemaVersion: 1,
		Tool:          jsonTool{Name: "spofcheck", Version: opt.Version},
		Summary: jsonSummary{
			ResourcesScanned: rep.ResourcesScanned,
			Providers:        rep.Providers,
			Findings:         jsonCounts{High: rep.Count(rules.High), Medium: rep.Count(rules.Medium), Low: rep.Count(rules.Low)},
			Skipped:          len(rep.Skipped),
			Ignored:          len(rep.Ignored),
			Score:            map[string]any{"overall": scoreOf(rep.Score.Overall)},
		},
		Findings: []jsonFinding{},
		Skipped:  []jsonSkipped{},
		Ignored:  []jsonIgnored{},
	}
	if out.Summary.Providers == nil {
		out.Summary.Providers = []string{}
	}
	for _, cat := range rules.Categories {
		out.Summary.Score[string(cat)] = scoreOf(rep.Score.ByCategory[cat])
	}
	for _, f := range rep.Findings {
		refs := f.Rule.References
		if refs == nil {
			refs = []string{}
		}
		out.Findings = append(out.Findings, jsonFinding{
			RuleID: f.Rule.ID, Severity: f.Severity.String(), Category: string(f.Rule.Category), Provider: f.Rule.Provider,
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
	fmt.Fprintf(&b, "**%s**\n\n", summary(rep))

	if len(rep.Findings) == 0 {
		b.WriteString("No findings.\n\n")
	} else {
		b.WriteString("| Severity | Rule | Resource | What is wrong | Fix |\n|---|---|---|---|---|\n")
		for _, f := range rep.Findings {
			fmt.Fprintf(&b, "| %s | %s | `%s` | %s | %s |\n",
				strings.ToUpper(f.Severity.String()), f.Rule.ID, f.Resource, mdEscape(f.Message), mdEscape(f.Rule.Remediation))
		}
		b.WriteString("\n")
	}

	b.WriteString("### Resilience score\n\n")
	if rep.Score.Overall == nil {
		b.WriteString("n/a (no checks applied to this file)\n\n")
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

	if len(rep.Ignored) > 0 {
		b.WriteString("### Ignored\n\nAccepted in the config file. They do not count towards the score.\n\n| Rule | Resource | Reason |\n|---|---|---|\n")
		for _, ig := range rep.Ignored {
			fmt.Fprintf(&b, "| %s | `%s` | %s |\n", ig.RuleID, ig.Resource, mdEscape(ig.Reason))
		}
		b.WriteString("\n")
	}
	if len(rep.Skipped) > 0 {
		b.WriteString("### Skipped\n\nChecks that could not be decided from this file.\n\n| Rule | Resource | Reason |\n|---|---|---|\n")
		for _, s := range rep.Skipped {
			fmt.Fprintf(&b, "| %s | `%s` | %s |\n", s.RuleID, s.Resource, mdEscape(s.Reason))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "---\n%s\n", Footer)
	_, err := io.WriteString(w, b.String())
	return err
}
