package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const codeDir = "../../testdata/code"

func TestGoldenCode(t *testing.T) {
	for format, ext := range extensions {
		t.Run(format, func(t *testing.T) {
			code, out, errOut := run(t, "scan", filepath.Join(codeDir, "shop"), "--format", format, "--fail-on", "none")
			if code != ExitOK || errOut != "" {
				t.Fatalf("exit %d: %s", code, errOut)
			}
			golden := filepath.Join(goldenDir, "code", "shop."+ext)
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

func TestCodeScan(t *testing.T) {
	shop := filepath.Join(codeDir, "shop")
	code, rep, _ := scanJSON(t, shop)
	if code != ExitFindings {
		t.Errorf("exit %d, want %d", code, ExitFindings)
	}
	// The two environments are stacks. The module they share is not: it is
	// read as part of each.
	var stacks []string
	for _, s := range rep.Stacks {
		stacks = append(stacks, s.Name)
	}
	if d := cmp.Diff([]string{"dev", "prod"}, stacks); d != "" {
		t.Fatalf("stacks (-want +got):\n%s", d)
	}
	var got []string
	for _, f := range rep.Findings {
		got = append(got, f.Stack+" "+f.RuleID+" "+f.Resource)
	}
	want := []string{
		"prod SPOF-AWS-001 module.orders.aws_db_instance.this",
		"prod SPOF-AWS-009 aws_s3_bucket.uploads",
		"prod SPOF-AWS-010 aws_vpc_endpoint.ecr",
		"dev SPOF-AWS-002 module.orders.aws_db_instance.this",
		"dev SPOF-AWS-005 aws_elasticache_replication_group.cache",
	}
	if d := cmp.Diff(want, got); d != "" {
		t.Errorf("findings (-want +got):\n%s", d)
	}

	_, text, _ := run(t, "scan", shop, "--fail-on", "none")
	for _, part := range []string{
		"Skipped (could not be decided from the code):",
		"min_size is not a fixed value in the code",
		"module.network could not be read",
		"Code scan: spofcheck read the *.tf files and ran nothing.",
		"2 checks were left undecided",
		"terraform show -json > state.json && spofcheck scan state.json",
		"1 module was not read because the source is not on disk (dev: module.network). `terraform\nget` downloads modules",
		"(count or for_each)",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("text report lacks %q:\n%s", part, text)
		}
	}
	_, md, _ := run(t, "scan", shop, "--fail-on", "none", "--format", "markdown")
	if !strings.Contains(md, "### Code scan\n\nspofcheck read the *.tf files and ran nothing.") {
		t.Errorf("markdown report lacks the code scan section:\n%s", md)
	}

	// One project named on the command line is a single scan, with no
	// stacks.
	_, one, _ := scanJSON(t, filepath.Join(shop, "prod"), "--fail-on", "none")
	if one.Stacks != nil || len(one.Findings) != 3 {
		t.Errorf("a single project: %+v", one)
	}
	// A plan or a state says nothing about a code scan.
	_, text, _ = run(t, "scan", filepath.Join(plansDir, "aws", "mixed.json"), "--fail-on", "none")
	if strings.Contains(text, "Code scan") {
		t.Errorf("a plan is reported as a code scan:\n%s", text)
	}
}

func TestInputFlag(t *testing.T) {
	// A tree with both code and a state: code by default, the state on
	// request.
	state, err := os.ReadFile(filepath.Join(estateDir, "aws", "prod", "eu-central-1", "network", "terraform.tfstate"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "live")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "terraform.tfstate"), state, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte("resource \"aws_s3_bucket\" \"a\" {\n  bucket = \"a\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, text, _ := run(t, "scan", dir, "--fail-on", "none")
	if !strings.Contains(text, "SPOF-AWS-009  aws_s3_bucket.a") || !strings.Contains(text, "Code scan:") {
		t.Errorf("auto must read the code:\n%s", text)
	}
	_, text, _ = run(t, "scan", dir, "--fail-on", "none", "--input", "state")
	if strings.Contains(text, "aws_s3_bucket.a") || strings.Contains(text, "Code scan:") || !strings.Contains(text, "SPOF-AWS") {
		t.Errorf("--input state must read the state:\n%s", text)
	}

	code, _, errOut := run(t, "scan", estateDir, "--input", "code")
	if code != ExitError || !strings.Contains(errOut, "no Terraform code found") {
		t.Errorf("--input code without code: exit %d, %s", code, errOut)
	}
	code, _, errOut = run(t, "scan", filepath.Join(codeDir, "shop"), "--input", "state")
	if code != ExitError || !strings.Contains(errOut, "nothing to scan") {
		t.Errorf("--input state without files: exit %d, %s", code, errOut)
	}
	code, _, errOut = run(t, "scan", dir, "--input", "plan")
	if code != ExitError || !strings.Contains(errOut, "unknown --input") {
		t.Errorf("a wrong --input: exit %d, %s", code, errOut)
	}

	// A project that does not parse is reported and does not stop the scan.
	tree := t.TempDir()
	for name, content := range map[string]string{
		"good/main.tf":   "provider \"aws\" {}\nresource \"aws_s3_bucket\" \"a\" {\n  bucket = \"a\"\n}\n",
		"broken/main.tf": "resource \"aws_s3_bucket\" \"a\" {\n",
	} {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, text, errOut = run(t, "scan", tree, "--fail-on", "none")
	if code != ExitOK || !strings.Contains(errOut, "skipped") || !strings.Contains(errOut, "broken") || !strings.Contains(text, "aws_s3_bucket.a") {
		t.Errorf("a broken project: exit %d\n%s\n%s", code, errOut, text)
	}
}

// Terraform's own files in a module folder (left by `terraform validate`)
// do not make that module a project.
func TestModuleFolderIsNotAProject(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"live/prod/main.tf":                   "provider \"aws\" {}\nresource \"aws_s3_bucket\" \"a\" {}\n",
		"modules/tracing/main.tf":             "resource \"aws_s3_bucket\" \"b\" {}\n",
		"modules/tracing/.terraform.lock.hcl": "",
		"live/scratch/main.tf":                "resource \"aws_s3_bucket\" \"c\" {}\n",
		"live/scratch/.terraform.lock.hcl":    "",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, rep, _ := scanJSON(t, dir)
	var stacks []string
	for _, s := range rep.Stacks {
		stacks = append(stacks, s.Name)
	}
	if d := cmp.Diff([]string{"live/prod", "live/scratch"}, stacks); d != "" {
		t.Fatalf("stacks (-want +got):\n%s", d)
	}
}
