package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chdir changes the working directory for one test.
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

// atTerminal makes the scan believe a person is watching stdout, and runs
// it from dir.
func atTerminal(t *testing.T, dir string, args ...string) (code int, stdout string) {
	t.Helper()
	old := isTerminal
	isTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { isTerminal = old })
	t.Setenv("NO_COLOR", "1")
	chdir(t, dir)
	var out, errOut bytes.Buffer
	code = Run("test", args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestScanAtATerminal(t *testing.T) {
	shop, err := filepath.Abs(filepath.Join(codeDir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	// No flags: a recap on screen, the report in a file.
	code, out := atTerminal(t, dir, "scan", shop)
	if code != ExitFindings {
		t.Errorf("exit %d, want %d", code, ExitFindings)
	}
	for _, want := range []string{
		"2 stacks · 15 resources · aws",
		"3 HIGH   2 MEDIUM   0 LOW     2 checks skipped     score 51/100",
		"HIGH    RDS instance is not Multi-AZ",
		"MEDIUM  S3 bucket has no versioning",
		"2 of the 5 findings are in dev, test or staging stacks.",
		"Report written to " + DefaultReport,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("recap lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "aws_db_instance") {
		t.Errorf("the recap lists single resources:\n%s", out)
	}
	written, err := os.ReadFile(filepath.Join(dir, DefaultReport))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(written), "## spofcheck report") || !strings.Contains(string(written), "aws_db_instance") {
		t.Errorf("%s is not the Markdown report:\n%s", DefaultReport, written)
	}

	// A flag that says where the report goes is obeyed, and no file appears.
	dir2 := t.TempDir()
	_, out = atTerminal(t, dir2, "scan", shop, "--format", "text")
	if !strings.Contains(out, "aws_db_instance") || strings.Contains(out, "Report written") {
		t.Errorf("--format text should print the full report:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir2, DefaultReport)); err == nil {
		t.Errorf("%s written although --format was given", DefaultReport)
	}
}

// Not at a terminal (a pipe, CI): the full report on stdout and no file.
func TestScanWithoutArgumentsOrTerminal(t *testing.T) {
	shop, err := filepath.Abs(filepath.Join(codeDir, "shop", "prod"))
	if err != nil {
		t.Fatal(err)
	}
	chdir(t, shop)
	code, out, errOut := run(t, "scan")
	if code != ExitFindings || errOut != "" {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "aws_db_instance") {
		t.Errorf("want the full report on stdout:\n%s", out)
	}
	if _, err := os.Stat(DefaultReport); err == nil {
		os.Remove(DefaultReport)
		t.Errorf("%s written without a terminal", DefaultReport)
	}
}
