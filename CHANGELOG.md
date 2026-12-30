# Changelog

What each release changed, newest first. Versions follow [semantic versioning](https://semver.org/): until 1.0, a minor version may change behaviour, and the notes say when it does.

## v0.1.0

The first release.

### What it does

- **Scans Terraform and OpenTofu code.** `spofcheck scan` reads the `*.tf` files below the current directory and reports reliability risks. It runs nothing, not even Terraform, and needs no credentials, no `terraform init` and no network.
- **Scans plans and states** for a deeper look: `terraform show -json` output, or a `terraform.tfstate` file as it is.
- **Scans many projects at once.** A repository with one project per folder gives one report, one "stack" per project, with a score for each and for the whole.
- **23 rules:** 10 for AWS, 12 for Google Cloud and one for Kubernetes workloads managed with the Terraform `kubernetes` provider. They cover redundancy, data protection, change safety and capacity. `spofcheck rules` lists them and `spofcheck explain <ID>` gives the reasoning, the fix and the references.
- **Never guesses.** A check that rests on a value the input does not fix is skipped and listed with the reason, not reported as a finding and not counted as a pass.
- **Three output formats:** text, Markdown and JSON (`schema_version` 1). At a terminal, the counts by severity are printed and the full report is written to `spofcheck-report.md`.
- **Accepted risks stay visible.** `.spofcheck.yaml` takes an `ignore` list, each entry with a mandatory reason, and severity overrides. Findings in development, test, QA and staging stacks are reported apart from the production ones.
- **Binaries** for Linux, macOS and Windows on x86-64 and ARM64.

### What it does not do yet

- **Azure.** Eight Azure rules are written but held back until they have been verified on a real Azure codebase. Azure resources are counted, and the report says they were not checked.
- **macOS and Windows** binaries are built but not yet tested the way the Linux ones are.

### How it was verified

The AWS, Google Cloud and Kubernetes rules were run on four real Terraform codebases, the largest with 820 projects and 16,597 resources (scanned in about 2.5 seconds), and their findings compared with the code and, where a state was available, with what is deployed.
