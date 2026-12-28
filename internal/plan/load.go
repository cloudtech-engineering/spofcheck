package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"
)

// ErrNotPlan is returned when the input is not `terraform show -json` output.
var ErrNotPlan = errors.New("input is not a Terraform plan or state in JSON")

const howTo = `produce it with:
  terraform plan -out=tfplan
  terraform show -json tfplan > plan.json
A terraform.tfstate file can also be scanned as it is.`

// LoadFile reads a plan or state JSON file. The path "-" reads standard input.
func LoadFile(path string) (*Plan, error) {
	var (
		data []byte
		err  error
	)
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	return Load(data)
}

// Load parses a plan or a state and auto-detects the format: plan or state
// JSON from `terraform show -json`, or a native terraform.tfstate file.
func Load(data []byte) (*Plan, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("%w: it does not parse as JSON (%v); a binary plan file must be converted first, %s", ErrNotPlan, err, howTo)
	}
	_, hasPlanned := probe["planned_values"]
	_, hasChanges := probe["resource_changes"]
	_, hasValues := probe["values"]
	switch {
	case isRawState(probe):
		return loadRawState(data)
	case hasPlanned || hasChanges:
		return loadPlan(data)
	case hasValues:
		return loadState(data)
	case probe["format_version"] != nil:
		// A valid but empty state or plan: nothing to scan.
		var v struct {
			TerraformVersion string `json:"terraform_version"`
		}
		_ = json.Unmarshal(data, &v)
		return &Plan{Kind: "state", TerraformVersion: v.TerraformVersion}, nil
	}
	return nil, fmt.Errorf("%w: no planned_values or values key found; %s", ErrNotPlan, howTo)
}

func loadPlan(data []byte) (*Plan, error) {
	var p tfjson.Plan
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotPlan, err)
	}
	out := &Plan{Kind: "plan", TerraformVersion: p.TerraformVersion}

	changes := map[string]*tfjson.ResourceChange{}
	for _, rc := range p.ResourceChanges {
		if rc != nil {
			changes[rc.Address] = rc
		}
	}
	var cfg *tfjson.ConfigModule
	if p.Config != nil {
		cfg = p.Config.RootModule
	}
	if p.PlannedValues == nil || p.PlannedValues.RootModule == nil {
		return out, nil
	}
	walk(p.PlannedValues.RootModule, func(sr *tfjson.StateResource) {
		rc := changes[sr.Address]
		if rc != nil && rc.Change != nil && rc.Change.Actions.Delete() {
			return
		}
		r := newResource(sr)
		if rc != nil && rc.Change != nil {
			r.Unknown, _ = rc.Change.AfterUnknown.(map[string]any)
			r.Sensitive, _ = rc.Change.AfterSensitive.(map[string]any)
		}
		r.Refs, r.Configured = refsFor(cfg, r)
		out.Resources = append(out.Resources, r)
	})
	sortResources(out.Resources)
	return out, nil
}

func loadState(data []byte) (*Plan, error) {
	var s tfjson.State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotPlan, err)
	}
	out := &Plan{Kind: "state", TerraformVersion: s.TerraformVersion}
	if s.Values == nil || s.Values.RootModule == nil {
		return out, nil
	}
	walk(s.Values.RootModule, func(sr *tfjson.StateResource) {
		out.Resources = append(out.Resources, newResource(sr))
	})
	sortResources(out.Resources)
	return out, nil
}

func walk(m *tfjson.StateModule, fn func(*tfjson.StateResource)) {
	if m == nil {
		return
	}
	for _, sr := range m.Resources {
		if sr == nil || sr.Mode != tfjson.ManagedResourceMode {
			continue
		}
		fn(sr)
	}
	for _, c := range m.ChildModules {
		walk(c, fn)
	}
}

func newResource(sr *tfjson.StateResource) Resource {
	r := Resource{
		Address:  sr.Address,
		Type:     sr.Type,
		Name:     sr.Name,
		Module:   modulePath(sr.Address),
		Provider: providerName(sr.ProviderName, sr.Type),
		Values:   sr.AttributeValues,
	}
	if r.Values == nil {
		r.Values = map[string]any{}
	}
	if len(sr.SensitiveValues) > 0 {
		_ = json.Unmarshal(sr.SensitiveValues, &r.Sensitive)
	}
	return r
}

func sortResources(rs []Resource) {
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].Address < rs[j].Address })
}

// providerName reduces "registry.terraform.io/hashicorp/google-beta" to
// "google". When the plan carries no provider name, the resource type prefix
// is used.
func providerName(full, typ string) string {
	name := full
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		name, _, _ = strings.Cut(typ, "_")
	}
	if name == "google-beta" {
		name = "google"
	}
	return name
}

// splitAddress splits a resource address on dots that are outside brackets
// and quotes, so module.a["x.y"].aws_s3_bucket.b yields four parts.
func splitAddress(addr string) []string {
	var parts []string
	depth, inQuote, start := 0, false, 0
	for i := 0; i < len(addr); i++ {
		switch c := addr[i]; {
		case c == '"' && (i == 0 || addr[i-1] != '\\'):
			inQuote = !inQuote
		case inQuote:
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '.' && depth == 0:
			parts = append(parts, addr[start:i])
			start = i + 1
		}
	}
	return append(parts, addr[start:])
}

// modulePath returns the module part of an address, with instance keys.
func modulePath(addr string) string {
	parts := splitAddress(addr)
	var mod []string
	for i := 0; i+1 < len(parts) && parts[i] == "module"; i += 2 {
		mod = append(mod, parts[i], parts[i+1])
	}
	return strings.Join(mod, ".")
}

func stripIndex(s string) string {
	if i := strings.IndexByte(s, '['); i >= 0 {
		return s[:i]
	}
	return s
}

// ConfigAddress returns an address with every instance key removed:
// module.a["x"].aws_subnet.b[0] becomes module.a.aws_subnet.b.
func ConfigAddress(addr string) string {
	parts := splitAddress(addr)
	for i := range parts {
		parts[i] = stripIndex(parts[i])
	}
	return strings.Join(parts, ".")
}

// refsFor finds the configuration block of r and collects, per attribute,
// the resources its expressions refer to, and the set of arguments that the
// configuration sets at all.
func refsFor(root *tfjson.ConfigModule, r Resource) (map[string][]string, map[string]bool) {
	mod := root
	if r.Module != "" {
		parts := splitAddress(r.Module)
		for i := 1; i < len(parts) && mod != nil; i += 2 {
			call := mod.ModuleCalls[stripIndex(parts[i])]
			if call == nil {
				mod = nil
				break
			}
			mod = call.Module
		}
	}
	if mod == nil {
		return nil, nil
	}
	for _, cr := range mod.Resources {
		if cr == nil || cr.Mode != tfjson.ManagedResourceMode || cr.Type != r.Type || cr.Name != r.Name {
			continue
		}
		refs := map[string][]string{}
		configured := map[string]bool{}
		for attr, expr := range cr.Expressions {
			configured[attr] = true
			collectRefs(refs, attr, expr, r.Module)
		}
		if len(refs) == 0 {
			refs = nil
		}
		return refs, configured
	}
	return nil, nil
}

func collectRefs(out map[string][]string, key string, e *tfjson.Expression, module string) {
	if e == nil || e.ExpressionData == nil {
		return
	}
	if cleaned := cleanRefs(e.References, module); len(cleaned) > 0 {
		out[key] = mergeRefs(out[key], cleaned)
	}
	for _, block := range e.NestedBlocks {
		for attr, nested := range block {
			collectRefs(out, key+"."+attr, nested, module)
		}
	}
}

var refRe = regexp.MustCompile(`^([a-z][a-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_-]*)(\[[^\]]*\])?`)

// cleanRefs turns Terraform's reference list (which repeats each traversal
// prefix, for example "aws_subnet.a[0].id", "aws_subnet.a[0]", "aws_subnet.a")
// into resource addresses, absolute to the root module.
func cleanRefs(raw []string, module string) []string {
	seen := map[string]bool{}
	indexed := map[string]bool{}
	var out []string
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, ref := range raw {
		head, _, _ := strings.Cut(ref, ".")
		switch head {
		case "count", "each", "path", "terraform", "self":
			continue
		case "var", "local", "module", "data":
			add(UnresolvedPrefix + ref)
			continue
		}
		m := refRe.FindStringSubmatch(ref)
		if m == nil {
			add(UnresolvedPrefix + ref)
			continue
		}
		addr := m[1] + "." + m[2] + m[3]
		if module != "" {
			addr = module + "." + addr
		}
		if m[3] != "" {
			indexed[stripLastIndex(addr)] = true
		}
		add(addr)
	}
	// Keep the most specific form: drop "aws_subnet.a" when "aws_subnet.a[0]"
	// is also listed.
	kept := out[:0]
	for _, a := range out {
		if indexed[a] {
			continue
		}
		kept = append(kept, a)
	}
	sort.Strings(kept)
	return kept
}

func stripLastIndex(addr string) string {
	if strings.HasSuffix(addr, "]") {
		if i := strings.LastIndexByte(addr, '['); i >= 0 {
			return addr[:i]
		}
	}
	return addr
}

func mergeRefs(a, b []string) []string {
	seen := map[string]bool{}
	for _, s := range a {
		seen[s] = true
	}
	for _, s := range b {
		if !seen[s] {
			a = append(a, s)
		}
	}
	sort.Strings(a)
	return a
}
