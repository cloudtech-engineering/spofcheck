// Package cli implements the spofcheck commands. cmd/spofcheck only calls Run.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/cloudtech-engineering/spofcheck/internal/config"
	"github.com/cloudtech-engineering/spofcheck/internal/engine"
	"github.com/cloudtech-engineering/spofcheck/internal/report"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"

	// Rule packages register their rules in init().
	_ "github.com/cloudtech-engineering/spofcheck/internal/rules/aws"
	_ "github.com/cloudtech-engineering/spofcheck/internal/rules/gcp"
	_ "github.com/cloudtech-engineering/spofcheck/internal/rules/kubernetes"
)

// Exit codes, as documented in the README.
const (
	ExitOK       = 0
	ExitFindings = 1
	ExitError    = 2
)

// errFindings signals findings at or above --fail-on. It is not printed.
var errFindings = errors.New("findings at or above the --fail-on severity")

const defaultConfig = ".spofcheck.yaml"

// Run executes spofcheck with args and returns the process exit code.
func Run(version string, args []string, stdout, stderr io.Writer) int {
	root := newRoot(version, stdout, stderr)
	root.SetArgs(args)
	err := root.Execute()
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, errFindings):
		return ExitFindings
	}
	fmt.Fprintf(stderr, "spofcheck: %v\n", err)
	return ExitError
}

func newRoot(version string, stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "spofcheck",
		Short: "Find the single points of failure in your Terraform",
		Long: `spofcheck reads Terraform or OpenTofu code, a plan or a state, and reports
reliability risks on AWS and Google Cloud, and in Kubernetes workloads
managed with Terraform. It runs offline, needs no credentials and runs
nothing, not even Terraform.

  spofcheck scan              the *.tf files below this directory
  spofcheck scan plan.json    a plan, from "terraform show -json tfplan"
  spofcheck scan state.json   a state, from "terraform show -json"`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(newScan(version, stdout, stderr), newInventory(stdout, stderr), newRules(stdout), newExplain(stdout), newVersion(version, stdout))
	return root
}

func newVersion(version string, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := fmt.Fprintf(stdout, "spofcheck %s\n", version)
			return err
		},
	}
}

// providerAliases maps what people type to Terraform provider names.
var providerAliases = map[string]string{
	"aws": "aws", "google": "google", "gcp": "google",
	"kubernetes": "kubernetes", "k8s": "kubernetes",
}

func parseProviders(in []string) ([]string, error) {
	var out []string
	for _, p := range in {
		key := strings.ToLower(strings.TrimSpace(p))
		if key == "azure" || key == "azurerm" {
			return nil, fmt.Errorf("the Azure rules are not part of this release: use aws, google or kubernetes")
		}
		name, ok := providerAliases[key]
		if !ok {
			return nil, fmt.Errorf("unknown provider %q: use aws, google or kubernetes", p)
		}
		out = append(out, name)
	}
	return out, nil
}

// DefaultReport is the file a scan writes its report to when it is run at a
// terminal without --format or --output.
const DefaultReport = "spofcheck-report.md"

// isTerminal reports whether w is a terminal a person is looking at. A
// variable so that tests can stand in for one.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// colors says whether to colour output on w, and whether the terminal has
// 256 colours. NO_COLOR switches colour off (https://no-color.org).
func colors(w io.Writer) (color, orange bool) {
	if !isTerminal(w) || os.Getenv("NO_COLOR") != "" {
		return false, false
	}
	return true, strings.Contains(os.Getenv("TERM"), "256color") || os.Getenv("COLORTERM") != ""
}

func newScan(version string, stdout, stderr io.Writer) *cobra.Command {
	var (
		format, output, failOn, configPath, input string
		providers                                 []string
	)
	cmd := &cobra.Command{
		Use:   "scan [directory | plan.json | terraform.tfstate]...",
		Short: "Scan Terraform code, a plan or a state and report reliability risks",
		Long: `Scan Terraform code, a plan or a state. Without arguments it scans the
current directory. There are three levels:

  Code   spofcheck scan
         Reads the *.tf files below a directory. Needs nothing else. Decides
         what the code writes as a fixed value, and skips what comes from a
         variable without a value, a data source, a module that is not on
         disk or another resource. Each project found is one "stack".

  Plan   terraform plan -out=tfplan
         terraform show -json tfplan > plan.json
         spofcheck scan plan.json
         Decides what the code leaves open: every variable, module and
         default is resolved. The one to run in CI on a pull request.

  State  terraform show -json > state.json
         spofcheck scan state.json
         What is deployed now. A terraform.tfstate file is accepted as it is.

A directory with *.tf files is read as code. A directory without them is
searched for *.tfstate and *.json files, each one a stack named after its
folder. --input code or --input state settles it when a directory holds both.

At a terminal, with neither --format nor --output, scan prints the
number of findings of each severity and writes the full report to
spofcheck-report.md in the current directory.
When the output is piped or redirected, as in CI, the full report goes to
stdout. --format and --output always do what they say.

Exit codes: 0 no findings at or above --fail-on, 1 findings at or above
--fail-on, 2 the input could not be read or parsed.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				args = []string{"."}
			}
			validFormat := false
			for _, f := range report.Formats {
				validFormat = validFormat || f == format
			}
			if !validFormat {
				return fmt.Errorf("unknown --format %q: use text, json or markdown", format)
			}
			var threshold rules.Severity
			if failOn != "none" {
				var err error
				if threshold, err = rules.ParseSeverity(failOn); err != nil {
					return fmt.Errorf("unknown --fail-on %q: use low, medium, high or none", failOn)
				}
			}
			only, err := parseProviders(providers)
			if err != nil {
				return err
			}
			if input != inputAuto && input != inputCode && input != inputState {
				return fmt.Errorf("unknown --input %q: use auto, code or state", input)
			}

			known := func(id string) bool { _, ok := rules.Get(id); return ok }
			var cfg *config.Config
			if _, statErr := os.Stat(configPath); statErr == nil || cmd.Flags().Changed("config") {
				if cfg, err = config.Load(configPath, known); err != nil {
					return err
				}
			}

			single, multi, err := loadInputs(args, input, stderr)
			if err != nil {
				return err
			}
			opts := engine.Options{Rules: rules.All(), Config: cfg, Providers: only}
			var rep *engine.Report
			if single != nil {
				rep = engine.Run(single, opts)
			} else {
				rep = engine.RunAll(multi, opts)
			}

			color, orange := colors(stdout)
			if isTerminal(stdout) && !cmd.Flags().Changed("format") && !cmd.Flags().Changed("output") {
				f, err := os.Create(DefaultReport)
				if err != nil {
					return fmt.Errorf("cannot write the report to %s: %w (use --output to write it elsewhere, or --format text to print it)", DefaultReport, err)
				}
				defer f.Close()
				if err := report.Render(f, "markdown", rep, report.Options{Version: version}); err != nil {
					return err
				}
				if err := report.Recap(stdout, rep, report.Options{Version: version, Color: color, Orange: orange}); err != nil {
					return err
				}
				if note := report.AzureNote(rep); note != "" {
					fmt.Fprintln(stdout, note)
				}
				fmt.Fprintf(stdout, "For the whole report check: %s\n", DefaultReport)
				if threshold != 0 && rep.Worst() >= threshold {
					return errFindings
				}
				return nil
			}

			out := stdout
			if output != "" {
				color = false
				f, err := os.Create(output)
				if err != nil {
					return fmt.Errorf("cannot write the report to %s: %w", output, err)
				}
				defer f.Close()
				out = f
			}
			if err := report.Render(out, format, rep, report.Options{Version: version, Color: color, Orange: orange}); err != nil {
				return err
			}
			if output != "" {
				fmt.Fprintf(stderr, "Report written to %s\n", output)
			}
			if threshold != 0 && rep.Worst() >= threshold {
				return errFindings
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "text", "Output format: text, json, markdown")
	cmd.Flags().StringVar(&output, "output", "", "Write the report to a file instead of stdout")
	cmd.Flags().StringVar(&failOn, "fail-on", "high", "Exit non-zero at or above this severity: low, medium, high, none")
	cmd.Flags().StringVar(&configPath, "config", defaultConfig, "Path to config file")
	cmd.Flags().StringVar(&input, "input", inputAuto, "What to read in a directory: code (*.tf files), state (plan and state files), or auto (code when there is any)")
	cmd.Flags().StringSliceVar(&providers, "provider", nil, "Limit to providers: aws, google, kubernetes")
	return cmd
}

func newInventory(stdout, stderr io.Writer) *cobra.Command {
	var providers []string
	input := inputAuto
	cmd := &cobra.Command{
		Use:   "inventory <directory | plan.json | terraform.tfstate>...",
		Short: "List the resource types in the input and which rules cover them",
		Long: `List every resource type found in the input, how many resources there are of
each, and the rules that apply to it. Types without a rule are read by scan
and not judged, so this shows how much of an estate a scan speaks for.

The output holds type names and counts only: no names, addresses or values.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("inventory needs a file or a directory: spofcheck inventory plan.json")
			}
			return nil
		},
		RunE: func(_ *cobra.Command, args []string) error {
			only, err := parseProviders(providers)
			if err != nil {
				return err
			}
			single, multi, err := loadInputs(args, input, stderr)
			if err != nil {
				return err
			}
			opts := engine.Options{Rules: rules.All(), Providers: only}
			var rep *engine.Report
			if single != nil {
				rep = engine.Run(single, opts)
			} else {
				rep = engine.RunAll(multi, opts)
			}
			tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "COUNT\tTYPE\tRULES")
			covered := 0
			for _, t := range rep.Types {
				ids := "-"
				if len(t.Rules) > 0 {
					ids = strings.Join(t.Rules, ", ")
					covered++
				}
				fmt.Fprintf(tw, "%d\t%s\t%s\n", t.Count, t.Type, ids)
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			_, err = fmt.Fprintf(stdout, "\n%d resources of %d types. Rules cover %d resources of %d types.\n",
				rep.ResourcesScanned, len(rep.Types), rep.ResourcesChecked, covered)
			return err
		},
	}
	cmd.Flags().StringSliceVar(&providers, "provider", nil, "Limit to providers: aws, google, kubernetes")
	return cmd
}

func newRules(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "rules",
		Short: "List every rule with its severity and category",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tSEVERITY\tCATEGORY\tTITLE")
			for _, r := range rules.All() {
				m := r.Meta()
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.ID, m.Severity, m.Category.Label(), m.Title)
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			_, err := fmt.Fprintf(stdout, "\n%d rules. Run `spofcheck explain <ID>` for the reasoning and the fix.\n", len(rules.All()))
			return err
		},
	}
}

func newExplain(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "explain <rule ID>",
		Short: "Show the reasoning, fix and references for a rule",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("explain needs one rule ID, for example: spofcheck explain SPOF-AWS-001")
			}
			return nil
		},
		RunE: func(_ *cobra.Command, args []string) error {
			r, ok := rules.Get(args[0])
			if !ok {
				return fmt.Errorf("unknown rule %q: run `spofcheck rules` for the list", args[0])
			}
			m := r.Meta()
			var b strings.Builder
			fmt.Fprintf(&b, "%s  %s\n\n", m.ID, m.Title)
			fmt.Fprintf(&b, "Severity:   %s\n", m.Severity)
			fmt.Fprintf(&b, "Category:   %s\n", m.Category.Label())
			fmt.Fprintf(&b, "Provider:   %s\n", m.Provider)
			fmt.Fprintf(&b, "Applies to: %s\n\n", strings.Join(m.Resources, ", "))
			fmt.Fprintf(&b, "Why it matters\n  %s\n\n", m.Rationale)
			fmt.Fprintf(&b, "Fix\n  %s\n", m.Remediation)
			if len(m.References) > 0 {
				b.WriteString("\nReferences\n")
				for _, ref := range m.References {
					fmt.Fprintf(&b, "  %s\n", ref)
				}
			}
			_, err := io.WriteString(stdout, b.String())
			return err
		},
	}
}
