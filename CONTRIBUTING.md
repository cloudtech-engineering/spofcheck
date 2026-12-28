# Contributing

Thank you for looking. Two kinds of contribution matter most:

1. **Reports of false positives.** A reliability tool that cries wolf gets switched off. If spofcheck reported something that is not a risk, open an issue with the rule ID, the resource type and the relevant attributes. Never paste a whole plan: plans can contain secrets.
2. **New rules.** See below.

## Ground rules

- **Reliability only.** No security, cost or style rules.
- **No network, no credentials.** The binary reads one JSON file. It must not import `net/http` or a cloud SDK; a test enforces this.
- **No false certainty.** If a value is unknown until apply, the check is skipped. A missed finding is acceptable. A wrong finding is not.
- **No new dependencies** without discussing it in an issue first.

## Development

You need Go 1.23 or later and [staticcheck](https://staticcheck.dev).

```bash
make build      # bin/spofcheck
make install    # into Go's bin directory, on your PATH
make test       # go test ./... -race
make lint       # gofmt, go vet, staticcheck
make golden     # regenerate golden files; read the diff before committing
make check      # lint + test; run this before opening a pull request
```

## How a rule is structured

A rule is one file, `internal/rules/<cloud>/spof_<cloud>_<nnn>.go`, with its test next to it. It registers itself in `init()`:

```go
func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-001",
			Title:       "RDS instance is not Multi-AZ",
			Category:    rules.Redundancy,
			Severity:    rules.High,
			Provider:    "aws",
			Resources:   []string{"aws_db_instance"},
			Rationale:   "What breaks, in one or two plain sentences.",
			Remediation: "Set multi_az = true",
			References:  []string{"https://registry.terraform.io/..."},
		},
		Fn: checkAWS001,
	})
}
```

The check function returns `rules.Passed()`, `rules.Failed(...)` or `rules.Skipped(...)`.

### Reading attributes

Use the helpers in `internal/rules` (`GetBool`, `GetInt`, `GetString`, `GetList`, `GetStrings`, `HasBlock`). Each returns `(value, known, present)`:

- `known` is false when the value is unknown until apply or marked sensitive. Return `rules.SkippedUnknown("attribute")`.
- `present` is false when the attribute is not set. The provider default applies: state it in a comment that cites the provider documentation.

Never read `r.Values[...]` directly.

### Rules that need more than one resource

Use `Index.Related(resource, attribute, type)` to follow a reference. When it returns `ok = false`, the relationship cannot be established from the plan (it goes through a variable, a module output, or something outside the plan). Return `Skipped`.

### What makes a good rule

- A single ordinary failure (one zone, one instance, one mistaken command) causes an outage or data loss. If it needs an unusual chain of events, it is probably not a rule.
- It can be decided from the plan alone.
- The attribute names and defaults are verified against the provider documentation, and the registry page is in `References`.
- The rationale and the fix are written for a tired engineer during an incident: what breaks, and what to change. No jargon without an explanation.

### Tests

Each rule needs at least four cases: fail, pass, skip (unknown value) and absent attribute (default behaviour). Add the resource to the fixtures in `testdata/plans/<cloud>/` (hand-written plan JSON, kept small) and run `make golden`.

### Checklist

- [ ] One rule per commit, with the prefix `feat:`.
- [ ] Rule ID is new. IDs are never reused or renumbered.
- [ ] Row added to `docs/MVP_SPEC.md` or its successor.
- [ ] `make check` passes.

## Commits

Small, one logical change each, with conventional prefixes: `feat:`, `fix:`, `test:`, `docs:`, `chore:`.
