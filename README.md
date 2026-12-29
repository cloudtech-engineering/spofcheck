# spofcheck

**Find the single points of failure in your Terraform before production finds them.**

`spofcheck` reads a Terraform (or OpenTofu) plan and reports reliability risks across **AWS, Azure and GCP**: databases without failover, workloads pinned to one zone, data without backups, resources one `terraform destroy` away from disappearing.

It needs no cloud credentials, makes no network calls and sends no telemetry. It is a single static binary that reads a JSON file.

> **Status: pre-release.** The MVP is under active development. Rule IDs and output formats may change before v0.1.0.

Built and maintained by [Cloudtech Engineering](https://cloudtech.engineering/spofcheck/).

---

## Why another scanner?

Security scanners for infrastructure as code are excellent and you should keep using them. They answer *"can someone get in?"*.

`spofcheck` answers a different question: ***"what happens when something breaks?"***

| | Security scanners (Checkov, Trivy, KICS) | Cloud-native advisors (Trusted Advisor, Resilience Hub, Azure Advisor) | spofcheck |
|---|---|---|---|
| Focus | Security and compliance | Reliability, one cloud each | Reliability only |
| Clouds | Multi-cloud | Single cloud | AWS, Azure, GCP with equivalent rules |
| Runs on | Code | Live accounts | Terraform plan, before deploy |
| Needs credentials | No | Yes | No |
| Cross-resource checks | Some | Some | Yes (for example one NAT gateway serving three zones) |

Reliability checks do exist inside security scanners, but they are scattered among hundreds of unrelated findings. `spofcheck` gives you one short, prioritised report that a team can act on in an afternoon.

## Quick start

```bash
# 1. Produce a plan in JSON
terraform plan -out=tfplan
terraform show -json tfplan > plan.json

# 2. Scan it
spofcheck scan plan.json
```

It also accepts a state, so you can review what is already deployed: either the output of `terraform show -json`, or a `terraform.tfstate` file as it is.

### Many Terraform projects at once

A repository with one Terraform project per folder has one state per folder, often in different buckets and accounts. `spofcheck` takes a directory and scans every state and plan it finds below it, in one report:

```bash
spofcheck scan ./states
```

Directories are searched for `*.tfstate` files and for `*.json` files written by `terraform show -json`. Each file is one **stack** in the report, named after its folder (`prod/eu-central-1/network`), with its own score and a combined score for everything. Other JSON files and `.terraform` folders are passed over.

To collect the states, let Terraform fetch them: every project already knows its own backend. [examples/pull-states.sh](examples/pull-states.sh) runs `terraform state pull` in each project folder, in parallel, and then scans the result:

```bash
curl -fsSLO https://raw.githubusercontent.com/cloudtech-engineering/spofcheck/main/examples/pull-states.sh
chmod +x pull-states.sh
./pull-states.sh path/to/terraform/repo
```

It plans nothing, locks nothing and changes nothing. Projects that are not initialised yet get a `terraform init` first; a project whose state cannot be read is reported and the rest carry on. Set `ONLY=prod` to limit it to paths containing that text, and `TF=tofu` for OpenTofu.

Each stack is checked on its own. A rule that needs two resources (a NAT gateway and the subnets it serves) finds them only when both are in the same state.

For AWS, when `AWS_PROFILE` is not set and a folder on a project's path has the name of one of your AWS profiles, the script runs Terraform with that profile for that project. A repository laid out as `aws/<account>/...` with one profile per account then works in one run.

State files contain secrets. The script writes them to a private directory under `~/.cache/spofcheck`, outside your repository. Delete it when you are done.

### Example output

```
spofcheck v0.1.0 · 47 resources · aws, azurerm
Checked 19 of 47 resources. The other 28 are of a type no rule covers; `spofcheck inventory`
lists them.

HIGH    SPOF-AWS-001  aws_db_instance.orders
        RDS instance is not Multi-AZ. An availability zone outage takes the database down.
        Fix: set multi_az = true

HIGH    SPOF-AWS-006  aws_nat_gateway.main
        One NAT gateway serves private subnets in 3 availability zones.
        If eu-west-1a fails, workloads in the other two zones lose outbound access.
        Fix: one NAT gateway per zone, each with its own route table

MEDIUM  SPOF-AZ-005   azurerm_storage_account.assets
        Storage account uses locally redundant storage (LRS).
        Fix: use ZRS, GRS or GZRS for data you cannot recreate

What was checked:
  RULE           PASSED  FAILED  SKIPPED  CHECK
  SPOF-AWS-001        2       1        0  RDS instance is not Multi-AZ
  SPOF-AWS-006        0       1        0  One zonal NAT gateway serves several availability zones
  SPOF-AZ-005         3       1        0  Storage account is locally redundant
  ...

Resilience score: 62/100
  Redundancy       48   Data protection  71
  Change safety    80   Capacity         55

3 findings (2 high, 1 medium, 0 low) · 2 checks skipped
```

## Installation

With Go 1.23 or later:

```bash
go install github.com/cloudtech-engineering/spofcheck/cmd/spofcheck@latest
```

That puts `spofcheck` in Go's bin directory (`$(go env GOPATH)/bin`, usually `~/go/bin`). If the command is not found afterwards, add that directory to your `PATH`.

To build from a checkout instead:

```bash
git clone https://github.com/cloudtech-engineering/spofcheck.git
cd spofcheck
make install
```

Binaries on the Releases page, Homebrew and a container image are planned for v0.1.0 and after.

The report says how many resources the rules looked at, and lists each rule with how often it passed, failed or was skipped. "No findings" speaks only for the resources that were checked. For a scan of many projects, the stacks table shows the stacks with findings or skipped checks, worst first, and counts the rest in one line.

A stack with `dev`, `development`, `test`, `tests` or `testing` as a part of its name is treated as a development or test environment. Its findings are reported in full, after the production ones, with a note that the choice may be deliberate there. Severity, score and exit code are not affected; use the `ignore` list to accept them.

To see what a scan does not cover, list the resource types in your input and the rules that apply to each:

```bash
spofcheck inventory plan.json
```

The output holds type names and counts only.

## Usage

```
spofcheck scan <plan.json | terraform.tfstate | directory>... [flags]

Flags:
  --format string     Output format: text, json, markdown (default "text")
  --output string     Write the report to a file instead of stdout
  --fail-on string    Exit non-zero at or above this severity: low, medium, high, none (default "high")
  --config string     Path to config file (default ".spofcheck.yaml")
  --provider strings  Limit to providers: aws, azurerm, google, kubernetes

spofcheck inventory <paths>     List the resource types in the input and which rules cover them
spofcheck rules                 List every rule with its severity and category
spofcheck explain SPOF-AWS-001  Show the reasoning, fix and references for a rule
```

### Exit codes

| Code | Meaning |
|---|---|
| 0 | No findings at or above `--fail-on` |
| 1 | Findings at or above `--fail-on` |
| 2 | Could not read or parse the input |

### In CI

```yaml
# GitHub Actions
- run: terraform plan -out=tfplan && terraform show -json tfplan > plan.json
- run: spofcheck scan plan.json --format markdown --output spofcheck.md --fail-on high
- run: cat spofcheck.md >> "$GITHUB_STEP_SUMMARY"
  if: always()
```

## Configuration

Not everything needs to be highly available. A development database on a single zone is a sensible way to save money. Tell `spofcheck` what you have decided:

```yaml
# .spofcheck.yaml
ignore:
  - rule: SPOF-AWS-001
    resource: aws_db_instance.dev_*
    reason: Dev database, accepted risk

severity:
  SPOF-GCP-007: low
```

When several stacks are scanned at once, an ignore entry can be limited to some of them with a `stack` pattern:

```yaml
ignore:
  - rule: SPOF-GCP-001
    stack: gcp/*-dev/*
    resource: "*"
    reason: Dev projects run zonal databases on purpose
```

Every ignored finding is still counted in the report summary, with its reason, so accepted risks stay visible.

## What it checks

Rules are grouped in four categories. Each cloud gets equivalent coverage where the services are comparable.

| Category | Question it answers | Examples |
|---|---|---|
| **Redundancy** | Does it survive the loss of one zone or one instance? | Single-AZ databases, zonal clusters, one NAT gateway for many zones |
| **Data protection** | Can you get the data back? | Backups disabled, no point-in-time recovery, no object versioning |
| **Change safety** | Can a mistake delete it? | No deletion protection, no final snapshot, no purge protection |
| **Capacity** | Does it survive the loss of one node? | Scaling groups and node pools with a minimum of one |

The MVP ships with eight rules per cloud, plus rules added after the first scans of real projects: two more for AWS, four more for Google Cloud and one for Kubernetes workloads managed with the Terraform `kubernetes` provider. Run `spofcheck rules` for the current list or see [docs/MVP_SPEC.md](docs/MVP_SPEC.md).

### What it does not check

- **Security.** Use Checkov, Trivy or Prowler.
- **Cost.** Use Infracost.
- **Anything not in the plan.** Resources created by hand or by other tools are invisible to it.
- **Runtime behaviour.** It cannot tell you whether your failover actually works. Only a game day can.

A clean report means the obvious structural risks are absent. It does not mean the system is resilient.

## The resilience score

The score runs from 0 to 100 and is the weighted share of applicable checks that pass, per category and overall. High-severity findings weigh more than low ones. It is a way to track a codebase over time, not a certification, and comparing scores between different systems is not meaningful.

## Privacy and trust

- Runs entirely offline. No network access, no telemetry, no update checks.
- Reads only the files or directories you give it and writes only where you tell it.
- Never asks for cloud credentials.
- Plan files can contain secrets. `spofcheck` never prints attribute values other than the ones a rule evaluates, and none of the built-in rules evaluate sensitive attributes.

## Need a deeper review?

`spofcheck` finds what can be seen in code. The harder questions are about what cannot: whether backups restore, how long recovery really takes, what the on-call engineer sees at 3 a.m.

[Cloudtech Engineering](https://cloudtech.engineering/spofcheck/) runs resilience reviews for teams on AWS, Azure and GCP: a fixed-scope assessment of architecture, recovery objectives, observability and incident readiness, ending in a prioritised plan your team can execute.

If the report above raised questions, [get in touch](https://cloudtech.engineering/spofcheck/).

## Contributing

New rules are the most valuable contribution. See [CONTRIBUTING.md](CONTRIBUTING.md) for how a rule is structured and what makes a good one. Reports of false positives are equally welcome: a reliability tool that cries wolf gets switched off.

## License

Apache License 2.0. See [LICENSE](LICENSE).
