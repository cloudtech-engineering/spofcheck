package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const estateDir = "../../testdata/estate"

func TestStackName(t *testing.T) {
	tests := []struct {
		rel  string
		full bool
		want string
	}{
		{"gcp/platform/europe-west4/cloudsql/default.tfstate", false, "gcp/platform/europe-west4/cloudsql"},
		{"aws/prod/network/terraform.tfstate", false, "aws/prod/network"},
		{"aws/prod/network/plan.json", false, "aws/prod/network"},
		{"aws/prod/network/plan.json", true, "aws/prod/network/plan"},
		{"states/cloudsql.json", false, "states/cloudsql"},
		{"terraform.tfstate", false, "terraform"},
		{"prod.tfstate", false, "prod"},
	}
	for _, tt := range tests {
		if got := stackName(filepath.FromSlash(tt.rel), tt.full); got != tt.want {
			t.Errorf("stackName(%q, %v) = %q, want %q", tt.rel, tt.full, got, tt.want)
		}
	}
}

func TestGoldenEstate(t *testing.T) {
	for format, ext := range extensions {
		t.Run(format, func(t *testing.T) {
			code, out, errOut := run(t, "scan", estateDir, "--format", format, "--fail-on", "none")
			if code != ExitOK || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			golden := filepath.Join(goldenDir, "estate", "report."+ext)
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

type estateReport struct {
	Summary struct {
		ResourcesScanned int `json:"resources_scanned"`
	} `json:"summary"`
	Stacks []struct {
		Name string `json:"name"`
	} `json:"stacks"`
	Findings []struct {
		Stack    string `json:"stack"`
		RuleID   string `json:"rule_id"`
		Resource string `json:"resource"`
	} `json:"findings"`
}

func scanJSON(t *testing.T, args ...string) (int, estateReport, string) {
	t.Helper()
	code, out, errOut := run(t, append([]string{"scan", "--format", "json"}, args...)...)
	var rep estateReport
	if out != "" {
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	return code, rep, errOut
}

func TestScanDirectory(t *testing.T) {
	code, rep, _ := scanJSON(t, estateDir)
	if code != ExitFindings {
		t.Errorf("exit %d, want 1", code)
	}
	var names []string
	for _, s := range rep.Stacks {
		names = append(names, s.Name)
	}
	want := []string{
		"aws/dev/global/iam",
		"aws/prod/eu-central-1/network",
		"gcp/cloud-dev/europe-west4/gke",
		"gcp/platform/europe-west4/cloudsql",
		"gcp/platform/europe-west4/gke",
	}
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("stacks: notes.json and .terraform must be passed over (-want +got):\n%s", diff)
	}
	got := map[string]bool{}
	for _, f := range rep.Findings {
		got[f.RuleID+" "+f.Stack] = true
	}
	// The cross-resource rules work on a state: links are followed by ID.
	for rule, stack := range map[string]string{
		"SPOF-AWS-006": "aws/prod/eu-central-1/network",
		"SPOF-GCP-001": "gcp/platform/europe-west4/cloudsql",
		"SPOF-GCP-008": "gcp/platform/europe-west4/gke",
	} {
		if !got[rule+" "+stack] {
			t.Errorf("%s not reported in stack %q", rule, stack)
		}
	}
}

func TestScanSeveralPaths(t *testing.T) {
	sql := filepath.Join(estateDir, "gcp", "platform", "europe-west4", "cloudsql", "default.tfstate")
	mixed := filepath.Join(plansDir, "aws", "mixed.json")
	code, rep, errOut := scanJSON(t, sql, mixed, "--fail-on", "none")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if len(rep.Stacks) != 2 {
		t.Fatalf("stacks = %+v, want 2", rep.Stacks)
	}
	for _, f := range rep.Findings {
		if f.Stack == "" {
			t.Errorf("finding %s on %s has no stack", f.RuleID, f.Resource)
		}
	}

	// A single file keeps the single-file report: no stacks, no stack field.
	_, one, _ := scanJSON(t, sql, "--fail-on", "none")
	if one.Stacks != nil || one.Findings[0].Stack != "" {
		t.Errorf("a single file must not be reported as a stack: %+v", one)
	}
}

func TestScanDirectoryErrors(t *testing.T) {
	empty := t.TempDir()
	if err := os.WriteFile(filepath.Join(empty, "package.json"), []byte(`{"name": "x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, "scan", empty)
	if code != ExitError || !strings.Contains(errOut, "no Terraform plan or state files found") {
		t.Errorf("a directory without inputs: exit %d, %s", code, errOut)
	}

	// A broken state in a tree is reported and does not stop the scan.
	tree := t.TempDir()
	good, err := os.ReadFile(filepath.Join(estateDir, "aws", "dev", "global", "iam", "terraform.tfstate"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"a/terraform.tfstate": good, "b/terraform.tfstate": []byte(`{"version": 4, "resources": [{`)} {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, rep, errOut := scanJSON(t, tree)
	if code != ExitOK || len(rep.Stacks) != 1 || rep.Stacks[0].Name != "a" {
		t.Errorf("exit %d, stacks %+v", code, rep.Stacks)
	}
	if !strings.Contains(errOut, "skipped") || !strings.Contains(errOut, "b") {
		t.Errorf("the broken state must be named on stderr: %q", errOut)
	}

	// Named on the command line, the same file is an error.
	code, _, _ = run(t, "scan", filepath.Join(tree, "a", "terraform.tfstate"), filepath.Join(tree, "b", "terraform.tfstate"))
	if code != ExitError {
		t.Errorf("an unreadable file named explicitly: exit %d, want 2", code)
	}
}

func TestEstateOutputHasNoSecrets(t *testing.T) {
	for format := range extensions {
		_, out, errOut := run(t, "scan", estateDir, "--format", format, "--fail-on", "none")
		if strings.Contains(out+errOut, "FIXTURE-SECRET") {
			t.Errorf("%s output contains a value marked sensitive", format)
		}
	}
}

func TestEstateReportIsNotARowPerStack(t *testing.T) {
	for _, format := range []string{"text", "markdown"} {
		_, out, _ := run(t, "scan", estateDir, "--format", format, "--fail-on", "none")
		for _, want := range []string{
			"Checked 7 of 15 resources.",
			"7 findings (4 high, 3 medium, 0 low) · 2 in dev or test stacks",
			"development or test environment",
			"may be a deliberate choice",
			"1 other stack with no findings: 1 contains nothing spofcheck checks.",
			"SPOF-GCP-002",
		} {
			if !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
				t.Errorf("%s report lacks %q", format, want)
			}
		}
		// Production comes before dev and test.
		if strings.Index(out, "google_container_cluster.sandbox") < strings.Index(out, "google_container_cluster.prod") {
			t.Errorf("%s report lists a dev finding before a production one", format)
		}
		// The IAM stack has nothing to check, so it gets no row of its own.
		if strings.Contains(out, "aws/dev/global/iam") {
			t.Errorf("%s report lists a stack that nothing applied to", format)
		}
	}
}

func TestInventory(t *testing.T) {
	code, out, errOut := run(t, "inventory", estateDir)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	flat := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{
		"2 google_sql_database_instance SPOF-GCP-001, SPOF-GCP-002, SPOF-GCP-003, SPOF-GCP-004",
		"3 aws_subnet -",
		"15 resources of 9 types. Rules cover 7 resources of 4 types.",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("inventory lacks %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FIXTURE-SECRET") || strings.Contains(out, ".console") {
		t.Errorf("inventory prints more than type names and counts:\n%s", out)
	}
	// Covered types come before the others.
	if strings.Index(out, "google_container_node_pool") > strings.Index(out, "aws_subnet") {
		t.Errorf("covered types should be listed first:\n%s", out)
	}
	if code, _, _ := run(t, "inventory"); code != ExitError {
		t.Errorf("inventory without a path: exit %d, want 2", code)
	}
}
