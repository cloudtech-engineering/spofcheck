package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/engine"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
	"github.com/cloudtech-engineering/spofcheck/internal/score"
)

func sample() *engine.Report {
	meta := rules.Meta{ID: "SPOF-AWS-001", Category: rules.Redundancy, Severity: rules.High, Provider: "aws",
		Remediation: "Set multi_az = true", References: []string{"https://example.com/doc"}}
	rep := &engine.Report{
		ResourcesScanned: 3,
		Providers:        []string{"aws"},
		Findings: []engine.Finding{{Rule: meta, Severity: rules.High, Resource: "aws_db_instance.orders",
			Message: "RDS instance is not Multi-AZ. An availability zone outage takes the database down."}},
		Skipped: []engine.Skipped{{RuleID: "SPOF-AWS-008", Resource: "aws_autoscaling_group.web", Reason: "min_size is unknown until apply"}},
		Ignored: []engine.Ignored{{RuleID: "SPOF-AWS-001", Resource: "aws_db_instance.dev_main", Reason: "Dev database, accepted risk"}},
	}
	rep.Score = score.Compute([]score.Check{
		{Category: rules.Redundancy, Severity: rules.High, Passed: false},
		{Category: rules.Redundancy, Severity: rules.Medium, Passed: true},
	})
	return rep
}

func render(t *testing.T, format string, rep *engine.Report, opt Options) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(&buf, format, rep, opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestText(t *testing.T) {
	out := render(t, "text", sample(), Options{Version: "v0.1.0"})
	for _, want := range []string{
		"spofcheck v0.1.0 · 3 resources · aws\n",
		"HIGH    SPOF-AWS-001  aws_db_instance.orders\n",
		"        RDS instance is not Multi-AZ. An availability zone outage takes the database down.\n",
		"        Fix: set multi_az = true\n",
		"Resilience score: 38/100\n",
		"  Redundancy       38   Data protection  n/a\n",
		"  Change safety    n/a  Capacity         n/a\n",
		"1 finding (1 high, 0 medium, 0 low) · 1 check skipped · 1 finding ignored\n",
		"Reason: Dev database, accepted risk",
		"min_size is unknown until apply",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text output lacks %q\n---\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, Footer+"\n") {
		t.Error("text output must end with the footer line")
	}
	if strings.Contains(out, "\x1b[") {
		t.Error("no colour codes unless asked")
	}
	if !strings.Contains(render(t, "text", sample(), Options{Version: "v", Color: true}), "\x1b[1;31mHIGH") {
		t.Error("colour requested but not applied")
	}
}

func TestJSON(t *testing.T) {
	out := render(t, "json", sample(), Options{Version: "0.1.0"})
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["schema_version"].(float64) != 1 {
		t.Error("schema_version must be 1")
	}
	if _, ok := got["input"].(string); !ok {
		t.Error("input must always be present")
	}
	sum := got["summary"].(map[string]any)
	sc := sum["score"].(map[string]any)
	if sc["overall"].(float64) != 38 || sc["redundancy"].(float64) != 38 {
		t.Errorf("score = %v", sc)
	}
	if v, present := sc["capacity"]; !present || v != nil {
		t.Errorf("a category without checks must be null, got %v", v)
	}
	f := got["findings"].([]any)[0].(map[string]any)
	if f["rule_id"] != "SPOF-AWS-001" || f["severity"] != "high" || f["category"] != "redundancy" || f["remediation"] != "Set multi_az = true" {
		t.Errorf("finding = %v", f)
	}
	if sum["skipped"].(float64) != 1 || sum["ignored"].(float64) != 1 {
		t.Errorf("summary = %v", sum)
	}

	empty := render(t, "json", &engine.Report{Score: score.Compute(nil)}, Options{Version: "x"})
	for _, want := range []string{`"findings": []`, `"skipped": []`, `"ignored": []`, `"providers": []`, `"overall": null`} {
		if !strings.Contains(empty, want) {
			t.Errorf("empty JSON report lacks %s\n%s", want, empty)
		}
	}
}

func TestMarkdown(t *testing.T) {
	out := render(t, "markdown", sample(), Options{Version: "v0.1.0"})
	for _, want := range []string{
		"| HIGH | SPOF-AWS-001 | `aws_db_instance.orders` |",
		"| **38/100** | 38 | n/a | n/a | n/a |",
		"### Ignored",
		"### Skipped",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown output lacks %q\n---\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, Footer+"\n") {
		t.Error("markdown output must end with the footer line")
	}
}

func TestNoFindings(t *testing.T) {
	rep := &engine.Report{ResourcesScanned: 1, Providers: []string{"aws"}, Score: score.Compute(nil)}
	out := render(t, "text", rep, Options{Version: "v"})
	if !strings.Contains(out, "No findings.") || !strings.Contains(out, "Resilience score: n/a") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestUnknownFormat(t *testing.T) {
	if err := Render(&bytes.Buffer{}, "sarif", sample(), Options{}); err == nil {
		t.Error("unknown format must be an error")
	}
}

func TestWrap(t *testing.T) {
	lines := wrap("One NAT gateway serves private subnets in 3 availability zones. If eu-west-1a fails, workloads in the other two zones lose outbound access.", 92)
	if len(lines) != 2 {
		t.Errorf("wrap produced %d lines: %q", len(lines), lines)
	}
	for _, l := range lines {
		if len(l) > 92 {
			t.Errorf("line too long: %q", l)
		}
	}
}

// A finding that covers many resources names the first ones and counts the
// rest, in text and Markdown. JSON keeps every one.
func TestLongListsAreCut(t *testing.T) {
	rep := sample()
	first := rep.Findings[0]
	rep.Findings = nil
	for i := 0; i < 25; i++ {
		f := first
		f.Resource = fmt.Sprintf("aws_s3_bucket.logs[%02d]", i)
		rep.Findings = append(rep.Findings, f)
	}
	for _, format := range []string{"text", "markdown"} {
		out := render(t, format, rep, Options{})
		for _, want := range []string{"aws_s3_bucket.logs[09]", "and 15 more (the JSON output lists all)"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s lacks %q:\n%s", format, want, out)
			}
		}
		if strings.Contains(out, "aws_s3_bucket.logs[10]") {
			t.Errorf("%s lists more than %d resources:\n%s", format, maxListed, out)
		}
	}
	if out := render(t, "json", rep, Options{}); !strings.Contains(out, "aws_s3_bucket.logs[24]") {
		t.Errorf("json must list every resource:\n%s", out)
	}
}
