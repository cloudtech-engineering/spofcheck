# spofcheck

**Find the single points of failure in your Terraform before production finds them.**

`spofcheck` reads your Terraform (or OpenTofu) code, and for a deeper look a plan or a state, and reports reliability risks on **AWS and Google Cloud**, and in **Kubernetes** workloads managed with Terraform: databases without failover, workloads pinned to one zone, data without backups, resources one `terraform destroy` away from disappearing.

It needs no cloud credentials, makes no network calls and sends no telemetry. It is a single static binary that reads files and runs nothing, not even Terraform.

> **Status: v0.1.0, the first release.** It covers AWS, Google Cloud and Kubernetes. Azure is next: see [what is not in this release](#what-is-in-this-release-and-what-is-not-yet).

Built and maintained by [Cloudtech Engineering](https://cloudtech.engineering/spofcheck/).

---

## Why another scanner?

Security scanners for infrastructure as code are excellent and you should keep using them. They answer *"can someone get in?"*.

`spofcheck` answers a different question: ***"what happens when something breaks?"***

| | Security scanners (Checkov, Trivy, KICS) | Cloud-native advisors (Trusted Advisor, Resilience Hub, Azure Advisor) | spofcheck |
|---|---|---|---|
| Focus | Security and compliance | Reliability, one cloud each | Reliability only |
| Clouds | Multi-cloud | Single cloud | AWS and Google Cloud with equivalent rules, plus Kubernetes; Azure is planned |
| Runs on | Code | Live accounts | Terraform code, plan or state |
| Needs credentials | No | Yes | No |
| Cross-resource checks | Some | Some | Yes (for example one NAT gateway serving three zones) |

Reliability checks do exist inside security scanners, but they are scattered among hundreds of unrelated findings. `spofcheck` gives you one short, prioritised report that a team can act on in an afternoon.

## Quick start

```bash
cd path/to/terraform/repo
spofcheck scan
```

That reads the `*.tf` files below the current directory and reports what the code itself fixes. It needs nothing else: no `terraform init`, no credentials, no state.

At a terminal you get the number of findings of each severity, and the full report is written to `spofcheck-report.md`:

```
3 HIGH   21 MEDIUM   0 LOW
For the whole report check: spofcheck-report.md
```

When the output is piped or redirected, as in CI, the full report goes to stdout and no file is written. `--format` and `--output` always do what they say; see [Usage](#usage).

### Three levels of scan

| Scan | Command | Reads | Decides |
|---|---|---|---|
| **Code** | `spofcheck scan` | `*.tf` files | What is written as a fixed value: literals, variables with a default or a value in `terraform.tfvars`, locals, modules on disk |
| **Plan** | `spofcheck scan plan.json` | `terraform show -json tfplan` | What will exist after the change, with every variable, module and default resolved. The one to run in CI on a pull request |
| **State** | `spofcheck scan terraform.tfstate` | The state, as a file or from `terraform show -json` | What is deployed now, including settings made outside this code |

A code scan never guesses. Where a value comes from a variable without a value, a data source, a module that is not on disk or an attribute of another resource, the check is **skipped**, and the report lists it with the reason. The more of your configuration is passed in from outside, the more a code scan skips, and the more the next level adds. The end of every code scan says how many checks were skipped and how to decide the ones a deeper scan can decide.

Three things to know about a code scan:

- **Projects.** A directory with `*.tf` files is scanned as a project when no other directory calls it as a module and it configures a provider or a backend (or Terraform has been run in it). Each project is one **stack** in the report. A module is read as part of every project that calls it.
- **Modules.** Modules with a relative `source` are read from disk. Registry and Git modules are read when Terraform has downloaded them (`.terraform/modules`); `terraform get` does that without touching the backend. A module that cannot be read is named in the report, and checks that depend on what it may contain are skipped. A module that is handed no resource of the project, such as a module that only produces tags, does not hold up the checks of other resources.
- **Variables.** Defaults, `terraform.tfvars` and `*.auto.tfvars` are used. Values given with `-var`, `-var-file` or `TF_VAR_` are not seen, so a finding can rest on a default that your pipeline overrides.

In a directory that holds both code and state files, the code is read. Use `--input state` to read the plan and state files instead.

### Plan and state

```bash
terraform plan -out=tfplan
terraform show -json tfplan > plan.json
spofcheck scan plan.json
```

A state is accepted as the output of `terraform show -json`, or as a `terraform.tfstate` file as it is.

### Many Terraform projects at once

A code scan of a repository covers every project in it. For the state level, a repository with one Terraform project per folder has one state per folder, often in different buckets and accounts. `spofcheck` takes a directory and scans every state and plan it finds below it, in one report:

```bash
spofcheck scan ./states
```

A directory without `*.tf` files is searched for `*.tfstate` files and for `*.json` files written by `terraform show -json`. Each file is one **stack** in the report, named after its folder (`prod/eu-central-1/network`), with its own score and a combined score for everything. Other JSON files and `.terraform` folders are passed over.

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

`spofcheck scan --format text` on a small repository with two projects, `prod` and `dev` (shortened):

```
spofcheck v0.1.0 · 2 stacks · 15 resources · aws
Checked 9 of 15 resources. The other 6 are of a type no rule covers; `spofcheck inventory`
lists them.

prod  (11 resources, score 56/100)
----------------------------------

HIGH    SPOF-AWS-001  module.orders.aws_db_instance.this
        RDS instance is not Multi-AZ. An availability zone outage takes the database down.
        Fix: set multi_az = true

MEDIUM  SPOF-AWS-010  aws_vpc_endpoint.ecr
        Interface endpoint for com.amazonaws.eu-west-1.ecr.api has network interfaces in one
        availability zone only (eu-west-1a). If that zone fails, nothing in the VPC can reach the
        service through the endpoint.
        Fix: list subnets in two or more availability zones in subnet_ids

dev  (4 resources, score 44/100)
--------------------------------
But: "dev" in the stack name suggests a development, test, QA or staging environment, where
this may be a deliberate choice. If it is, record it under ignore in .spofcheck.yaml.

HIGH    SPOF-AWS-002  module.orders.aws_db_instance.this
        RDS instance has no automated backups (backup_retention_period = 0). Data cannot be restored
        to an earlier point in time.
        Fix: set backup_retention_period to 7 or more

Skipped (could not be decided from the code):
  SPOF-AWS-008  aws_autoscaling_group.web  [prod]
        min_size is not a fixed value in the code

What was checked:
  RULE           PASSED  FAILED  SKIPPED  CHECK
  SPOF-AWS-001        1       1        0  RDS instance is not Multi-AZ
  SPOF-AWS-002        1       1        0  RDS automated backups are disabled
  SPOF-AWS-008        0       0        1  Compute group can run with fewer than two instances
  ...

Resilience score: 51/100
  Redundancy       28   Data protection  58
  Change safety    100  Capacity         n/a

5 findings (3 high, 2 medium, 0 low) · 2 in non-production stacks · 2 checks skipped
```

### Reading the report

The report says how many resources the rules looked at, and lists each rule with how often it passed, failed or was skipped. "No findings" speaks only for the resources that were checked. For a scan of many projects, the stacks table shows the stacks with findings or skipped checks, worst first, and counts the rest in one line.

A stack with `dev`, `development`, `test`, `tests`, `testing`, `qa`, `staging` or `stage` as a part of its name is treated as a non-production environment. Its findings are reported in full, after the production ones, with a note that the choice may be deliberate there. Severity, score and exit code are not affected; use the `ignore` list to accept them.

To see what a scan does not cover, list the resource types in your input and the rules that apply to each:

```bash
spofcheck inventory plan.json
```

The output holds type names and counts only.

A finding that covers more than ten resources names the first ten and counts the rest; the JSON output lists all of them.

## Installation

**A binary.** Download the archive for your system from the [Releases page](https://github.com/cloudtech-engineering/spofcheck/releases), unpack it and put `spofcheck` somewhere on your `PATH`. There are builds for Linux, macOS and Windows, on x86-64 and ARM64. Each release carries a `checksums.txt` to verify the download against.

```bash
tar -xzf spofcheck_*_linux_amd64.tar.gz
sudo mv spofcheck /usr/local/bin/
spofcheck version
```

**With Go** 1.23 or later:

```bash
go install github.com/cloudtech-engineering/spofcheck/cmd/spofcheck@latest
```

That puts `spofcheck` in Go's bin directory (`$(go env GOPATH)/bin`, usually `~/go/bin`). If the command is not found afterwards, add that directory to your `PATH`.

**From a checkout:**

```bash
git clone https://github.com/cloudtech-engineering/spofcheck.git
cd spofcheck
make install
```

## Usage

```
spofcheck scan [directory | plan.json | terraform.tfstate]... [flags]

Without a path, scan reads the current directory.

Flags:
  --format string     Output format: text, json, markdown (default "text")
  --output string     Write the report to a file instead of stdout
  --fail-on string    Exit non-zero at or above this severity: low, medium, high, none (default "high")
  --config string     Path to config file (default ".spofcheck.yaml")
  --provider strings  Limit to providers: aws, google, kubernetes
  --input string      What to read in a directory: code, state, or auto (default "auto")

spofcheck inventory <paths>     List the resource types in the input and which rules cover them
spofcheck rules                 List every rule with its severity and category
spofcheck explain SPOF-AWS-001  Show the reasoning, fix and references for a rule
```

With neither `--format` nor `--output`, where the report goes depends on who is reading:

| Run | Result |
|---|---|
| At a terminal | The number of findings of each severity on screen, the full report as Markdown in `spofcheck-report.md` in the current directory (overwritten on each run) |
| Piped, redirected or in CI | The full report as text on stdout, no file |

Add `spofcheck-report.md` to `.gitignore` if you scan inside a repository. `--format text` prints the full report at a terminal, as before.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | No findings at or above `--fail-on` |
| 1 | Findings at or above `--fail-on` |
| 2 | Could not read or parse the input |

### In CI

A code scan needs no credentials and fits any pull request:

```yaml
# GitHub Actions
- run: spofcheck scan . --format markdown --output spofcheck.md --fail-on high
- run: cat spofcheck.md >> "$GITHUB_STEP_SUMMARY"
  if: always()
```

Where the pipeline already makes a plan, scan the plan: it decides what the code leaves open.

```yaml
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

Rules are grouped in four categories. AWS and Google Cloud get equivalent coverage where the services are comparable.

| Category | Question it answers | Examples |
|---|---|---|
| **Redundancy** | Does it survive the loss of one zone or one instance? | Single-AZ databases, zonal clusters, one NAT gateway for many zones |
| **Data protection** | Can you get the data back? | Backups disabled, no point-in-time recovery, no object versioning |
| **Change safety** | Can a mistake delete it? | No deletion protection, no final snapshot |
| **Capacity** | Does it survive the loss of one node? | Scaling groups and node pools with a minimum of one |

v0.1.0 has 23 rules: 10 for AWS, 12 for Google Cloud and one for Kubernetes workloads managed with the Terraform `kubernetes` provider. Run `spofcheck rules` for the list, `spofcheck explain <ID>` for the reasoning behind one, or see [docs/MVP_SPEC.md](docs/MVP_SPEC.md).

### What it does not check

- **Security.** Use Checkov, Trivy or Prowler.
- **Cost.** Use Infracost.
- **Anything not in the input.** Resources created by hand or by other tools are invisible to it.
- **Runtime behaviour.** It cannot tell you whether your failover actually works. Only a game day can.

A clean report means the obvious structural risks are absent. It does not mean the system is resilient.

### What is in this release, and what is not yet

The rules for AWS, Google Cloud and Kubernetes have been run on real Terraform codebases, as code and as state, and their findings compared with what is deployed. Two things have not had that test, and are next:

- **Azure.** Eight Azure rules are written and tested on written examples, but they have not been run on a real Azure codebase, so they are not part of v0.1.0. Azure resources in your input are counted and the report says they were not checked. If you can run a pre-release of the Azure rules on real code, please [open an issue](https://github.com/cloudtech-engineering/spofcheck/issues).
- **macOS and Windows.** The tool is developed and tested on Linux. Binaries for macOS and Windows are published and are expected to work (it is plain Go with no system dependencies), but they are not yet tested the way the Linux build is. Reports of problems are welcome.

[docs/ROADMAP.md](docs/ROADMAP.md) lists these and what else is planned. [CHANGELOG.md](CHANGELOG.md) lists what each release changed.

## The resilience score

The score runs from 0 to 100 and is the weighted share of applicable checks that pass, per category and overall. High-severity findings weigh more than low ones. It is a way to track a codebase over time, not a certification, and comparing scores between different systems is not meaningful.

A stack where one check applies and fails scores 0, however small the stack. Read the score next to the list of findings, not instead of it. The formula is up for review after this release; see the roadmap.

## Privacy and trust

- Runs entirely offline. No network access, no telemetry, no update checks.
- Reads only the files or directories you give it. Writes one file: the report, to `spofcheck-report.md` in the current directory when run at a terminal, or where `--output` says.
- Never asks for cloud credentials.
- A code scan reads `*.tf` and `*.tfvars` files only, and does not evaluate variables marked `sensitive`.
- Plan and state files can contain secrets. `spofcheck` never prints attribute values other than the ones a rule evaluates, and none of the built-in rules evaluate sensitive attributes.

## Need a deeper review?

`spofcheck` finds what can be seen in code. The harder questions are about what cannot: whether backups restore, how long recovery really takes, what the on-call engineer sees at 3 a.m.

[Cloudtech Engineering](https://cloudtech.engineering/spofcheck/) runs resilience reviews for teams on AWS, Azure and Google Cloud: a fixed-scope assessment of architecture, recovery objectives, observability and incident readiness, ending in a prioritised plan your team can execute.

If the report above raised questions, [get in touch](https://cloudtech.engineering/spofcheck/).

## Contributing

New rules are the most valuable contribution. See [CONTRIBUTING.md](CONTRIBUTING.md) for how a rule is structured and what makes a good one. Reports of false positives are equally welcome: a reliability tool that cries wolf gets switched off.

## License

Apache License 2.0. See [LICENSE](LICENSE).
