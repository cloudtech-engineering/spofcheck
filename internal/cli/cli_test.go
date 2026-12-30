package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

var update = flag.Bool("update", false, "rewrite the golden files (make golden)")

const (
	plansDir  = "../../testdata/plans"
	goldenDir = "../../testdata/golden"
)

// run executes spofcheck in-process from a directory without a config file.
func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run("test", args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func fixtures(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(plansDir, "*", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	return files
}

var extensions = map[string]string{"text": "txt", "json": "json", "markdown": "md"}

func TestGolden(t *testing.T) {
	for _, file := range fixtures(t) {
		cloud := filepath.Base(filepath.Dir(file))
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		for format, ext := range extensions {
			t.Run(cloud+"/"+name+"/"+format, func(t *testing.T) {
				code, out, errOut := run(t, "scan", file, "--format", format, "--fail-on", "none")
				if code != ExitOK {
					t.Fatalf("exit %d: %s", code, errOut)
				}
				golden := filepath.Join(goldenDir, cloud, name+"."+ext)
				if *update {
					if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(golden, []byte(out), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("%v (run `make golden` and review the diff)", err)
				}
				if diff := cmp.Diff(string(want), out); diff != "" {
					t.Errorf("output differs from %s (-want +got):\n%s", golden, diff)
				}
			})
		}
	}
}

func TestCleanFixturesHaveNoFindings(t *testing.T) {
	for _, cloud := range []string{"aws", "gcp", "kubernetes"} {
		file := filepath.Join(plansDir, cloud, "clean.json")
		code, out, errOut := run(t, "scan", file, "--format", "json", "--fail-on", "low")
		if code != ExitOK {
			t.Errorf("%s: exit %d, want 0. %s\n%s", file, code, errOut, out)
		}
	}
}

func TestMixedFixturesTriggerEveryRule(t *testing.T) {
	failed := map[string]bool{}
	for _, cloud := range []string{"aws", "gcp", "kubernetes"} {
		_, out, _ := run(t, "scan", filepath.Join(plansDir, cloud, "mixed.json"), "--format", "json", "--fail-on", "none")
		var rep struct {
			Findings []struct {
				RuleID string `json:"rule_id"`
			} `json:"findings"`
		}
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatal(err)
		}
		for _, f := range rep.Findings {
			failed[f.RuleID] = true
		}
	}
	all := rules.All()
	if len(all) != 23 {
		t.Errorf("%d rules registered, want 23", len(all))
	}
	for _, r := range all {
		if !failed[r.Meta().ID] {
			t.Errorf("%s never fires on the mixed fixtures", r.Meta().ID)
		}
	}
}

func TestExitCodes(t *testing.T) {
	mixed := filepath.Join(plansDir, "aws", "mixed.json")
	clean := filepath.Join(plansDir, "aws", "clean.json")
	dir := t.TempDir()
	garbage := filepath.Join(dir, "garbage.json")
	if err := os.WriteFile(garbage, []byte(`{"format_version": "1.2", "planned_values": {"root_module": {"resources": [{"addr`), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"findings at default threshold", []string{"scan", mixed}, ExitFindings},
		{"fail-on none", []string{"scan", mixed, "--fail-on", "none"}, ExitOK},
		{"fail-on low", []string{"scan", mixed, "--fail-on", "low"}, ExitFindings},
		{"clean", []string{"scan", clean}, ExitOK},
		{"missing file", []string{"scan", filepath.Join(dir, "nope.json")}, ExitError},
		{"truncated file", []string{"scan", garbage}, ExitError},
		{"no file", []string{"scan"}, ExitError},
		{"bad format", []string{"scan", clean, "--format", "sarif"}, ExitError},
		{"bad fail-on", []string{"scan", clean, "--fail-on", "urgent"}, ExitError},
		{"bad provider", []string{"scan", clean, "--provider", "oracle"}, ExitError},
		{"explicit config missing", []string{"scan", clean, "--config", filepath.Join(dir, "none.yaml")}, ExitError},
		{"unknown command", []string{"frobnicate"}, ExitError},
		{"rules", []string{"rules"}, ExitOK},
		{"explain", []string{"explain", "SPOF-AWS-001"}, ExitOK},
		{"explain lower case", []string{"explain", "spof-gcp-001"}, ExitOK},
		{"explain unknown", []string{"explain", "SPOF-AWS-999"}, ExitError},
		{"version", []string{"version"}, ExitOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, errOut := run(t, tt.args...)
			if code != tt.want {
				t.Errorf("exit %d, want %d (stderr: %s)", code, tt.want, errOut)
			}
			if code == ExitError && strings.TrimSpace(errOut) == "" {
				t.Error("an error exit needs a message on stderr")
			}
		})
	}
}

func TestMalformedInputExplainsItself(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "tfplan")
	if err := os.WriteFile(bin, []byte("PK\x03\x04binary plan"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, "scan", bin)
	if code != ExitError || !strings.Contains(errOut, "terraform show -json") {
		t.Errorf("exit %d, stderr %q: a binary plan must be answered with how to convert it", code, errOut)
	}
}

func TestNoSensitiveValuesInOutput(t *testing.T) {
	seen := false
	for _, file := range fixtures(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "FIXTURE-SECRET") {
			seen = true
		}
		for format := range extensions {
			_, out, errOut := run(t, "scan", file, "--format", format, "--fail-on", "none")
			if strings.Contains(out+errOut, "FIXTURE-SECRET") {
				t.Errorf("%s (%s): output contains a value marked sensitive", file, format)
			}
		}
	}
	if !seen {
		t.Error("no fixture contains a FIXTURE-SECRET value, so this test proves nothing")
	}
}

func TestConfigIgnoreAndSeverity(t *testing.T) {
	mixed := filepath.Join(plansDir, "aws", "mixed.json")
	_, before, _ := run(t, "scan", mixed, "--format", "json", "--fail-on", "none")
	var rep struct {
		Summary struct {
			Ignored int `json:"ignored"`
		} `json:"summary"`
		Findings []struct {
			RuleID   string `json:"rule_id"`
			Resource string `json:"resource"`
			Severity string `json:"severity"`
		} `json:"findings"`
		Ignored []struct {
			RuleID, Resource, Reason string
		} `json:"ignored"`
	}
	if err := json.Unmarshal([]byte(before), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) < 2 {
		t.Fatal("the mixed fixture needs at least two findings")
	}
	target, other := rep.Findings[0], rep.Findings[len(rep.Findings)-1]
	total := len(rep.Findings)

	cfg := filepath.Join(t.TempDir(), "spofcheck.yaml")
	content := fmt.Sprintf("ignore:\n  - rule: %s\n    resource: %q\n    reason: Accepted for the test\nseverity:\n  %s: low\n",
		target.RuleID, target.Resource, other.RuleID)
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	code, after, errOut := run(t, "scan", mixed, "--format", "json", "--fail-on", "none", "--config", cfg)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	rep.Findings, rep.Ignored = nil, nil
	if err := json.Unmarshal([]byte(after), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != total-1 || rep.Summary.Ignored != 1 {
		t.Errorf("%d findings and %d ignored, want %d and 1", len(rep.Findings), rep.Summary.Ignored, total-1)
	}
	for _, f := range rep.Findings {
		if f.RuleID == target.RuleID && f.Resource == target.Resource {
			t.Error("the ignored finding is still reported")
		}
		if f.RuleID == other.RuleID && f.Severity != "low" {
			t.Errorf("severity override not applied to %s: %s", f.RuleID, f.Severity)
		}
	}
	_, text, _ := run(t, "scan", mixed, "--fail-on", "none", "--config", cfg)
	if !strings.Contains(text, "Reason: Accepted for the test") {
		t.Error("an ignored finding must be listed in the report with its reason")
	}

	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("ignore:\n  - rule: SPOF-AWS-001\n    resource: a.b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "scan", mixed, "--config", bad); code != ExitError || !strings.Contains(errOut, "no reason") {
		t.Errorf("an ignore without a reason must be a config error: exit %d, %s", code, errOut)
	}
}

func TestOutputFileAndProviderFilter(t *testing.T) {
	mixed := filepath.Join(plansDir, "aws", "mixed.json")
	out := filepath.Join(t.TempDir(), "report.md")
	code, stdout, _ := run(t, "scan", mixed, "--format", "markdown", "--output", out, "--fail-on", "high")
	if code != ExitFindings {
		t.Errorf("exit %d, want 1: --output must not change the exit code", code)
	}
	if stdout != "" {
		t.Error("with --output nothing goes to stdout")
	}
	data, err := os.ReadFile(out)
	if err != nil || !strings.HasPrefix(string(data), "## spofcheck report") {
		t.Errorf("report file: %v", err)
	}

	code, text, _ := run(t, "scan", mixed, "--provider", "google")
	if code != ExitOK || !strings.Contains(text, "No findings.") {
		t.Errorf("an AWS plan filtered to google must have no findings: exit %d\n%s", code, text)
	}
}

func TestRulesAndExplain(t *testing.T) {
	_, out, _ := run(t, "rules")
	for _, r := range rules.All() {
		if !strings.Contains(out, r.Meta().ID) {
			t.Errorf("`rules` does not list %s", r.Meta().ID)
		}
	}
	_, out, _ = run(t, "explain", "SPOF-AWS-001")
	for _, want := range []string{"Why it matters", "Fix", "References", "aws_db_instance"} {
		if !strings.Contains(out, want) {
			t.Errorf("`explain` lacks %q:\n%s", want, out)
		}
	}
}

// Every rule must read well: the text is the product.
func TestRuleTextQuality(t *testing.T) {
	prefixes := map[string]string{"aws": "SPOF-AWS-", "google": "SPOF-GCP-", "kubernetes": "SPOF-K8S-"}
	for _, r := range rules.All() {
		m := r.Meta()
		if !strings.HasPrefix(m.ID, prefixes[m.Provider]) || prefixes[m.Provider] == "" {
			t.Errorf("%s: ID does not match provider %q", m.ID, m.Provider)
		}
		for field, text := range map[string]string{"title": m.Title, "rationale": m.Rationale, "remediation": m.Remediation} {
			if strings.ContainsAny(text, "!\u2014\u2013") {
				t.Errorf("%s: %s contains an exclamation mark or a long dash", m.ID, field)
			}
		}
		if strings.HasSuffix(m.Remediation, ".") {
			t.Errorf("%s: remediation must not end with a full stop (it follows \"Fix: \")", m.ID)
		}
		if len(m.References) == 0 {
			t.Errorf("%s: no references", m.ID)
		}
		for _, ref := range m.References {
			if !strings.HasPrefix(ref, "https://") {
				t.Errorf("%s: reference %q is not an https link", m.ID, ref)
			}
		}
	}
}

// The binary must not be able to reach the network or a cloud API.
func TestNoNetworkOrCloudSDK(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	out, err := exec.Command("go", "list", "-deps", "../../cmd/spofcheck").Output()
	if err != nil {
		t.Skipf("go list failed: %v", err)
	}
	banned := []string{"net/http", "github.com/aws/", "github.com/Azure/", "cloud.google.com/", "google.golang.org/api", "google.golang.org/grpc"}
	for _, dep := range strings.Fields(string(out)) {
		for _, b := range banned {
			if dep == b || strings.HasPrefix(dep, b) {
				t.Errorf("the binary depends on %s", dep)
			}
		}
	}
}

func TestLargePlanIsFast(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"format_version":"1.2","terraform_version":"1.9.0","planned_values":{"root_module":{"resources":[`)
	const n = 2000
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"address":"aws_db_instance.db[%d]","mode":"managed","type":"aws_db_instance","name":"db","index":%d,"provider_name":"registry.terraform.io/hashicorp/aws","values":{"multi_az":%t,"backup_retention_period":7,"deletion_protection":true}}`, i, i, i%2 == 0)
	}
	b.WriteString(`]}}}`)
	file := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	code, out, errOut := run(t, "scan", file, "--format", "json", "--fail-on", "none")
	elapsed := time.Since(start)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, fmt.Sprintf(`"resources_scanned": %d`, n)) {
		t.Error("not every resource was scanned")
	}
	if elapsed > 2*time.Second {
		t.Errorf("scanning %d resources took %s, the limit is 2s", n, elapsed)
	}
}

// Findings that say the same thing about several resources of a stack are
// printed once, with the addresses listed.
func TestIdenticalFindingsAreGrouped(t *testing.T) {
	file := filepath.Join(plansDir, "gcp", "mixed.json")
	_, text, _ := run(t, "scan", file, "--fail-on", "none")
	if !strings.Contains(text, "SPOF-GCP-011  2 resources, the same finding for each:\n          google_compute_instance.bastion\n          google_compute_instance.runner\n") {
		t.Errorf("text report does not group the two SPOF-GCP-011 findings:\n%s", text)
	}
	if n := strings.Count(text, "Both virtual machines in this Terraform project"); n != 1 {
		t.Errorf("the shared message is printed %d times, want once", n)
	}
	_, md, _ := run(t, "scan", file, "--fail-on", "none", "--format", "markdown")
	if !strings.Contains(md, "| SPOF-GCP-011 | `google_compute_instance.bastion`<br>`google_compute_instance.runner` |") {
		t.Errorf("markdown report does not group the two SPOF-GCP-011 findings:\n%s", md)
	}
	// The counts still count findings, and JSON keeps one entry per resource.
	if !strings.Contains(text, "15 findings (4 high, 11 medium, 0 low)") {
		t.Errorf("summary line changed:\n%s", text)
	}
	_, js, _ := run(t, "scan", file, "--fail-on", "none", "--format", "json")
	if n := strings.Count(js, `"rule_id": "SPOF-GCP-011"`); n != 2 {
		t.Errorf("JSON has %d SPOF-GCP-011 findings, want 2", n)
	}
}

func TestIdenticalSkipsAreGrouped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "prod", "cluster")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	instance := func(i int) string {
		return fmt.Sprintf(`{"index_key":%d,"attributes":{"id":"db/node-%d","metadata":[{"name":"node-%d","namespace":"db"}],"spec":[{"replicas":"1"}]}}`, i, i, i)
	}
	state := `{"version":4,"terraform_version":"1.9.0","serial":1,"lineage":"x","outputs":{},"resources":[{"mode":"managed","type":"kubernetes_stateful_set","name":"node","provider":"provider[\"registry.terraform.io/hashicorp/kubernetes\"]","instances":[` +
		instance(0) + "," + instance(1) + "," + instance(2) + `]}]}`
	if err := os.WriteFile(filepath.Join(dir, "terraform.tfstate"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(filepath.Dir(dir))

	_, text, _ := run(t, "scan", root, "--fail-on", "none")
	want := "Skipped (could not be decided from these files):\n  SPOF-K8S-001  3 resources, the same reason for each:  [prod/cluster]\n          kubernetes_stateful_set.node[0]\n          kubernetes_stateful_set.node[1]\n          kubernetes_stateful_set.node[2]\n        one of 3 instances"
	if !strings.Contains(text, want) {
		t.Errorf("text report does not group the three skipped checks:\n%s", text)
	}
	_, md, _ := run(t, "scan", root, "--fail-on", "none", "--format", "markdown")
	if !strings.Contains(md, "| SPOF-K8S-001 | `kubernetes_stateful_set.node[0]`<br>`kubernetes_stateful_set.node[1]`<br>`kubernetes_stateful_set.node[2]`  [prod/cluster] | one of 3 instances") {
		t.Errorf("markdown report does not group the three skipped checks:\n%s", md)
	}
	if !strings.Contains(text, "3 checks skipped") {
		t.Errorf("summary line does not count each skipped check:\n%s", text)
	}
}

// The Azure rules are not in this release. An Azure plan must not read as
// clean, and asking for the provider must say why it is refused.
func TestAzureIsNotChecked(t *testing.T) {
	_, out, _ := run(t, "rules")
	if strings.Contains(out, "SPOF-AZ-") {
		t.Errorf("`rules` lists Azure rules:\n%s", out)
	}
	for _, format := range []string{"text", "markdown"} {
		code, out, errOut := run(t, "scan", filepath.Join(plansDir, "azure", "mixed.json"), "--format", format)
		if code != ExitOK {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		if !strings.Contains(strings.Join(strings.Fields(out), " "), "Azure resources were not checked: the Azure rules are not part of this release.") {
			t.Errorf("%s report does not say Azure was not checked:\n%s", format, out)
		}
	}
	code, _, errOut := run(t, "scan", filepath.Join(plansDir, "azure", "mixed.json"), "--provider", "azure")
	if code != ExitError || !strings.Contains(errOut, "Azure rules are not part of this release") {
		t.Errorf("--provider azure: exit %d, %s", code, errOut)
	}
}
