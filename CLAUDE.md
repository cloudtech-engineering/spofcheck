# CLAUDE.md

Guidance for Claude Code working in this repository.

## What this project is

`spofcheck` is an open-source CLI that reads Terraform or OpenTofu code (`*.tf`), a plan (JSON) or a state, and reports **reliability** risks across AWS, Azure and GCP. It is built and maintained by Cloudtech Engineering, a small DevOps/SRE consultancy.

Read `README.md` for the user-facing promise and `docs/MVP_SPEC.md` for the rule catalogue and acceptance criteria. Those two files are the specification. If code and spec disagree, stop and ask which one is right.

**Current goal: make the MVP work against real Terraform code, then release v0.1.0.** The 24 rules of the original catalogue are implemented, and more are added as real projects show what is missing. What is left is in the acceptance criteria of `docs/MVP_SPEC.md`.

## Non-negotiable constraints

These protect the one thing the product sells, which is trust.

1. **No network access.** No HTTP clients, no update checks, no telemetry, no analytics. Do not import `net/http` anywhere in the binary.
2. **No cloud credentials.** Never read credential files or environment variables such as `AWS_*`, `ARM_*`, `GOOGLE_*`. Do not import cloud provider SDKs.
3. **No secrets in output.** A finding may print the resource address and the specific attributes the rule evaluated. Never dump whole resource bodies. Never evaluate or print attributes marked sensitive in the plan.
4. **No false certainty.** If a value is unknown until apply, the check is *skipped*, not passed and not failed. See "Unknown values" below.
5. **Reliability only.** Do not add security, cost or style rules, however tempting. Scope is the product.

## Tech stack

- **Go 1.23+**, single static binary, `CGO_ENABLED=0`.
- **CLI:** `github.com/spf13/cobra`.
- **Plan parsing:** `github.com/hashicorp/terraform-json` (official types for `terraform show -json` output).
- **Code parsing:** `github.com/hashicorp/hcl/v2` with `github.com/zclconf/go-cty` (the parser and value types Terraform itself uses).
- **Config:** `gopkg.in/yaml.v3`.
- **Tests:** standard library `testing` plus `github.com/google/go-cmp` for diffs.

Keep dependencies to this list. If you believe another one is needed, say why and ask before adding it.

Module path: `github.com/cloudtech-engineering/spofcheck`. Both the organisation (`cloudtech-engineering`) and the project name (`spofcheck`) are confirmed.

## Commands

```bash
make build      # go build -o bin/spofcheck ./cmd/spofcheck
make install    # go install into Go's bin directory
make test       # go test ./... -race
make lint       # go vet ./... && staticcheck ./...
make golden     # regenerate golden output files (review the diff before committing)
make check      # lint + test; run this before calling any change done

./bin/spofcheck scan testdata/plans/aws/mixed.json
```

## Repository layout

```
cmd/spofcheck/          main.go only; calls internal/cli
internal/
  cli/                  The cobra commands, input discovery, end-to-end and golden tests
  plan/                 Load and normalise plan/state JSON into []Resource
  tfcode/               Read *.tf files into the same []Resource, as far as the files decide
  rules/                Rule interface, registry, shared helpers
    aws/                One file per rule: spof_aws_001.go + _test.go
    azure/              Written and tested, but not linked into the binary until verified on real code
    gcp/
    kubernetes/         Workloads managed with the Terraform kubernetes provider
  engine/               Runs rules over resources, applies config, builds Report
  score/                Resilience score calculation
  report/               Renderers: text, json, markdown
  config/               .spofcheck.yaml loading and validation
testdata/
  plans/{aws,azure,gcp}/  Plan JSON fixtures
  estate/                 A tree of native terraform.tfstate files, for directory scans
  code/                   Terraform projects as *.tf files, for code scans
  golden/                 Expected report output per fixture and format
docs/
  MVP_SPEC.md           Rule catalogue, implementation notes and acceptance criteria
  ROADMAP.md            Ideas that are out of scope for now
examples/               A GitHub Actions workflow and pull-states.sh
```

Everything under `internal/`. There is no public Go API in the MVP.

## Core design

### Input

These inputs must be accepted and auto-detected:

- **Plan:** resources live under `planned_values.root_module`, recursively through `child_modules`. Unknown values are described in `resource_changes[].change.after_unknown`. References between resources are in `configuration`.
- **State:** resources live under `values.root_module`. Nothing is unknown.
- **Native state:** a `terraform.tfstate` file (format version 4) is accepted as it is. Resources are under `resources[].instances[].attributes`. Nothing is unknown, and there is no configuration, so links between resources are followed by matching IDs.
- **Code:** a directory of `*.tf` files, read by `internal/tfcode` without running Terraform. Values the files do not fix are unknown, an undecided `count` or `for_each` sets `CountUnknown`, and modules that cannot be read are listed in `Plan.Opaque`. See "Input: Terraform code" in `docs/MVP_SPEC.md`. This is what `scan <directory>` reads when the directory holds code.

`scan` also takes a directory or several paths and reports each file found as a "stack". See "Input: native state files and many projects at once" in `docs/MVP_SPEC.md`.

`internal/plan` and `internal/tfcode` flatten all of them into:

```go
type Resource struct {
    Address   string                 // module.db.aws_db_instance.main
    Type      string                 // aws_db_instance
    Provider  string                 // aws | azurerm | google
    Values    map[string]any         // known attribute values
    Unknown   map[string]any         // mirrors after_unknown; nil for state
    Refs      map[string][]string    // attribute -> referenced addresses, from configuration
}
```

Skip resources whose planned action is `delete`. Skip data sources.

A rule must work on all three inputs without knowing which one it has. For code input the engine turns a failure into a skip when the rule's lookups in `Index` touched something the code does not decide (see `Index.Watch`), so a cross-resource rule needs no special case. Do not add one.

### Rules

```go
type Rule interface {
    Meta() Meta
    Check(r Resource, all Index) Result
}

type Meta struct {
    ID          string     // SPOF-AWS-001; never reuse or renumber an ID
    Title       string
    Category    Category   // Redundancy | DataProtection | ChangeSafety | Capacity
    Severity    Severity   // High | Medium | Low
    Provider    string
    Resources   []string   // resource types this rule applies to
    Rationale   string     // what breaks, in one or two sentences, plain language
    Remediation string     // the concrete change to make
    References  []string   // official provider docs or well-architected links
}

type Result struct {
    Status  Status   // Pass | Fail | Skip
    Message string   // specific to this resource; required for Fail and Skip
}
```

`Index` gives read-only lookup of all resources by type and by address, for cross-resource rules.

Rules self-register in `init()` into a package-level registry. The engine has no knowledge of individual rules.

### Unknown values

This is the most likely source of bugs. The rule:

- Attribute **known** in `Values` → evaluate.
- Attribute **absent and not unknown** → the provider default applies. Each rule must state the default explicitly in code with a comment citing the provider docs.
- Attribute **unknown** (`Unknown[attr] == true`) → return `Skip` with a message naming the attribute.

Use the helpers in `internal/rules` (`GetBool`, `GetInt`, `GetString`, `GetList`, `GetStrings`, `HasBlock`, each returning `(value, known, present)`). Never read `r.Values[...]` with a bare type assertion inside a rule.

One refinement: an argument the provider computes when it is left out is "unknown until apply" on a new resource even though nobody wrote it. `rules.OmittedInConfig` tells that case apart using the plan's configuration. A rule may then apply the service default instead of skipping, but only when that default is documented and certain. See "Computed arguments" in `docs/MVP_SPEC.md`.

### Cross-resource rules

Some of the most valuable findings need more than one resource (one NAT gateway for subnets in several zones; an S3 bucket with no matching versioning resource). These use `Refs` and `Index`. When the relationship cannot be established with confidence, for example because a reference passes through a module output the plan does not resolve, return `Skip`. A missed finding is acceptable. A wrong finding is not.

### Score

Per category: `100 × (weighted passes) / (weighted passes + weighted fails)`, weights High=5, Medium=3, Low=1. Skips and ignored findings are excluded. A category with no applicable checks shows `n/a`. Overall score is the same formula across all categories. Keep this in `internal/score` with table-driven tests.

### Output

- **text:** as in the README example. Sorted by severity, then rule ID, then address. Colour only when stdout is a TTY and `NO_COLOR` is unset.
- **json:** stable schema with a top-level `schema_version`. This is a public contract once released.
- **markdown:** suitable for a pull request comment or CI job summary.

The text and Markdown formats end with the same single-line footer pointing to `https://cloudtech.engineering/spofcheck/`. One line, no more. It is defined once in `internal/report`. The JSON format follows its schema and has no footer.

## Writing a rule

1. Find the rule in `docs/MVP_SPEC.md`.
2. **Verify every attribute name and default against the provider documentation** (see "Provider documentation" below). The spec was checked once against the docs, but not against real plan JSON. If it is wrong, fix the spec in the same commit and note it in the commit message.
3. Create `internal/rules/<cloud>/spof_<cloud>_<nnn>.go`.
4. Create the test next to it with at least four cases: fail, pass, skip (unknown), and absent attribute (default behaviour).
5. Add or extend a fixture under `testdata/plans/<cloud>/` and regenerate golden files.
6. Write `Rationale` and `Remediation` for a tired engineer during an incident: what breaks, and what to change. No jargon without explanation, no marketing.

### Provider documentation

The three providers in scope, and the versions the spec was checked against:

| Provider | Version | Registry docs |
|---|---|---|
| `hashicorp/aws` | v6.75.0 | https://registry.terraform.io/providers/hashicorp/aws/latest/docs |
| `hashicorp/azurerm` | v5.16.0 | https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs |
| `hashicorp/google` | v8.12.0 | https://registry.terraform.io/providers/hashicorp/google/latest/docs |

The registry pages are rendered with JavaScript and return an empty shell to a plain fetch. Read the same documentation as Markdown from each provider's GitHub repository instead:

```
https://raw.githubusercontent.com/hashicorp/terraform-provider-<aws|azurerm|google>/main/website/docs/r/<resource>.html.markdown
```

`<resource>` is the resource type without the provider prefix, for example `db_instance`, `postgresql_flexible_server`, `sql_database_instance`. Use the registry links in each rule's `References` (they are what users open in a browser).

Two things the docs do not tell you, so check them when writing a rule:

- **Shape in plan JSON.** Nested blocks arrive as a list of objects (`settings[0].backup_configuration[0].enabled`), and an omitted block is an empty list or missing key. The helpers in `internal/rules` must handle both.
- **Computed attributes.** An optional attribute the provider computes (for example `soft_delete_policy` on `google_storage_bucket`) is absent from `planned_values` and marked in `after_unknown`. That is "unknown", not "disabled".

Severity guide:

- **High:** a single ordinary failure (one zone, one instance, one bad command) causes an outage or unrecoverable data loss.
- **Medium:** recovery is possible but slow or lossy, or the failure needs two things to go wrong.
- **Low:** a hygiene gap that makes incidents harder.

## Testing

- Every rule has table-driven unit tests built from small inline `Resource` values.
- Every fixture in `testdata/plans/` has golden output for all three formats. `make golden` regenerates them; always read the diff.
- Fixtures are hand-written, minimal plan JSON. Do not try to generate them by running `terraform plan`: that needs provider credentials, which this project never touches. Model them on the documented JSON output format and keep each one small enough to read.
- Include one "clean" fixture per cloud that produces zero findings, to catch false positives.
- Include one fixture with nested modules and one with unknown values.
- Target: every rule file covered; no coverage percentage to chase beyond that.

## Out of scope for the MVP

Do not start work listed here without being asked.

- CloudFormation, Bicep, Pulumi, Kubernetes manifests and Helm charts. (Resources of the Terraform `kubernetes` provider are in scope.)
- Live account scanning.
- SARIF output, HTML reports, a web UI.
- Custom user-defined rules.
- Auto-fix.
- Homebrew tap, container image.

Note good ideas in `docs/ROADMAP.md` instead of building them.

## Working agreements

- **Ask before:** adding a dependency, changing a rule ID or severity already in the spec, changing the JSON schema, anything that touches the constraints at the top.
- **Only when the maintainer asks for it in the conversation:** push, tag, create a release, open or publish anything on GitHub, or change repository settings. Never do these on your own initiative.
- **Commits:** small, one logical change each, conventional prefixes (`feat:`, `fix:`, `test:`, `docs:`, `chore:`). One rule per commit.
- **When unsure whether something is a real reliability risk:** leave it out and add a note to `docs/ROADMAP.md`. Fewer, trustworthy rules beat broad coverage.
- **Error messages** tell the user what to do next. For example, when the input is not plan JSON: explain how to produce it with `terraform show -json`.
- **Tone of all user-facing text:** plain, specific, calm. No exclamation marks, no emoji, no sales language.
- Code, comments, commits and docs are in English.
