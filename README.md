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

It also accepts a state file exported with `terraform show -json`, so you can review what is already deployed.

### Example output

```
spofcheck v0.1.0 · 47 resources · aws, azurerm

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

Resilience score: 62/100
  Redundancy       48   Data protection  71
  Change safety    80   Capacity         55

3 findings (2 high, 1 medium, 0 low) · 2 checks skipped
```

## Installation

```bash
# Go
go install github.com/cloudtech-engineering/spofcheck/cmd/spofcheck@latest

# Or download a binary from the Releases page
```

Homebrew and a container image are planned for after v0.1.0.

## Usage

```
spofcheck scan <plan.json> [flags]

Flags:
  --format string     Output format: text, json, markdown (default "text")
  --output string     Write the report to a file instead of stdout
  --fail-on string    Exit non-zero at or above this severity: low, medium, high, none (default "high")
  --config string     Path to config file (default ".spofcheck.yaml")
  --provider strings  Limit to providers: aws, azurerm, google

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

Every ignored finding is still counted in the report summary, with its reason, so accepted risks stay visible.

## What it checks

Rules are grouped in four categories. Each cloud gets equivalent coverage where the services are comparable.

| Category | Question it answers | Examples |
|---|---|---|
| **Redundancy** | Does it survive the loss of one zone or one instance? | Single-AZ databases, zonal clusters, one NAT gateway for many zones |
| **Data protection** | Can you get the data back? | Backups disabled, no point-in-time recovery, no object versioning |
| **Change safety** | Can a mistake delete it? | No deletion protection, no final snapshot, no purge protection |
| **Capacity** | Does it survive the loss of one node? | Scaling groups and node pools with a minimum of one |

The MVP ships with 24 rules, eight per cloud. Run `spofcheck rules` for the current list or see [docs/MVP_SPEC.md](docs/MVP_SPEC.md).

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
- Reads only the file you give it and writes only where you tell it.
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
