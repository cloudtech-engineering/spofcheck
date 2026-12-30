package tfcode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
)

// ErrNoCode is returned for a directory without *.tf files.
var ErrNoCode = errors.New("no *.tf files")

// maxDepth bounds module nesting, and with it a module that calls itself.
const maxDepth = 10

// module is one directory of *.tf files, parsed and not yet evaluated.
type module struct {
	dir       string
	variables map[string]*variable
	locals    map[string]hcl.Expression
	resources []*block
	calls     []*block
	// configured is set when the directory configures a provider or a
	// backend, which a root module does and a reusable module does not.
	configured bool
}

// Info says what a directory of *.tf files is, without evaluating it.
type Info struct {
	// Configured: the directory has a provider block, a backend or a cloud
	// block. That marks a root module, one that Terraform is run in.
	Configured bool
	// Calls lists the directories of the modules it calls by relative path.
	Calls []string
}

// Inspect parses the *.tf files of dir. It returns ErrNoCode when there are
// none.
func Inspect(dir string) (Info, error) {
	m, err := parse(dir)
	if err != nil {
		return Info{}, err
	}
	info := Info{Configured: m.configured}
	for _, c := range m.calls {
		if a, ok := c.body.Attributes["source"]; ok {
			if src, ok := localSource(evalLiteral(a.Expr)); ok {
				info.Calls = append(info.Calls, filepath.Join(dir, src))
			}
		}
	}
	return info, nil
}

// localSource returns the path of a module source that is a relative path.
func localSource(v cty.Value) (string, bool) {
	if !v.IsKnown() || v.IsNull() || v.Type() != cty.String {
		return "", false
	}
	src := v.AsString()
	if strings.HasPrefix(src, "./") || strings.HasPrefix(src, "../") {
		return filepath.FromSlash(src), true
	}
	return "", false
}

type variable struct {
	def       hcl.Expression // nil without a default
	sensitive bool
}

// block is a resource or a module call.
type block struct {
	typ, name string // typ is empty for a module call
	body      *hclsyntax.Body
}

// parse reads the *.tf files of dir. Files that do not parse are an error:
// half a configuration would give half an answer.
func parse(dir string) (*module, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	m := &module{dir: dir, variables: map[string]*variable{}, locals: map[string]hcl.Expression{}}
	files := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".tf") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		f, diags := hclsyntax.ParseConfig(src, path, hcl.InitialPos)
		if diags.HasErrors() {
			return nil, fmt.Errorf("%s: %s", path, diags[0].Error())
		}
		files++
		body := f.Body.(*hclsyntax.Body)
		for _, b := range body.Blocks {
			switch {
			case b.Type == "variable" && len(b.Labels) == 1:
				v := &variable{}
				if a, ok := b.Body.Attributes["default"]; ok {
					v.def = a.Expr
				}
				if a, ok := b.Body.Attributes["sensitive"]; ok {
					if val, d := a.Expr.Value(nil); !d.HasErrors() && val.IsKnown() && !val.IsNull() && val.Type() == cty.Bool {
						v.sensitive = val.True()
					} else {
						v.sensitive = true
					}
				}
				m.variables[b.Labels[0]] = v
			case b.Type == "provider":
				m.configured = true
			case b.Type == "terraform":
				for _, nb := range b.Body.Blocks {
					if nb.Type == "backend" || nb.Type == "cloud" {
						m.configured = true
					}
				}
			case b.Type == "locals":
				for name, a := range b.Body.Attributes {
					m.locals[name] = a.Expr
				}
			case b.Type == "resource" && len(b.Labels) == 2:
				m.resources = append(m.resources, &block{typ: b.Labels[0], name: b.Labels[1], body: b.Body})
			case b.Type == "module" && len(b.Labels) == 1:
				m.calls = append(m.calls, &block{name: b.Labels[0], body: b.Body})
			}
		}
	}
	if files == 0 {
		return nil, ErrNoCode
	}
	return m, nil
}

// loader holds what is shared by every module of one root.
type loader struct {
	root      string
	parsed    map[string]*module
	installed map[string]string // module key ("vpc", "vpc.subnets") -> directory
	out       *plan.Plan
}

// scope is one instance of a module: its values and where it sits.
type scope struct {
	l    *loader
	mod  *module
	addr string // "module.db[0]", or "" for the root
	key  string // "db", as in .terraform/modules/modules.json
	vars map[string]cty.Value
	// varRefs holds, for a variable set by the calling module, the resources
	// its value refers to.
	varRefs map[string][]string
	locals  map[string]cty.Value
	busy    map[string]bool
	// unknownCount is set when this module instance, or one above it, has a
	// count or for_each that the files do not decide.
	unknownCount bool
	depth        int
}

// Load reads the root module in dir.
func Load(dir string) (*plan.Plan, error) {
	l := &loader{root: dir, parsed: map[string]*module{}, installed: installedModules(dir), out: &plan.Plan{Kind: plan.KindCode}}
	m, err := l.parse(dir)
	if err != nil {
		return nil, err
	}
	vars := map[string]cty.Value{}
	given, err := tfvars(dir)
	if err != nil {
		return nil, err
	}
	for name, v := range m.variables {
		switch val, ok := given[name]; {
		case v.sensitive:
			vars[name] = cty.DynamicVal
		case ok:
			vars[name] = val
		case v.def != nil:
			vars[name] = evalLiteral(v.def)
		default:
			vars[name] = cty.DynamicVal
		}
	}
	root := &scope{l: l, mod: m, vars: vars}
	root.expand()
	sort.SliceStable(l.out.Resources, func(i, j int) bool { return l.out.Resources[i].Address < l.out.Resources[j].Address })
	sort.Strings(l.out.Opaque)
	return l.out, nil
}

func (l *loader) parse(dir string) (*module, error) {
	if m, ok := l.parsed[dir]; ok {
		return m, nil
	}
	m, err := parse(dir)
	if err != nil {
		return nil, err
	}
	l.parsed[dir] = m
	return m, nil
}

// installedModules reads the list Terraform keeps of the modules it has
// downloaded for this root (written by `terraform init` or `terraform get`).
func installedModules(root string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(filepath.Join(root, ".terraform", "modules", "modules.json"))
	if err != nil {
		return out
	}
	var list struct {
		Modules []struct {
			Key string `json:"Key"`
			Dir string `json:"Dir"`
		} `json:"Modules"`
	}
	if json.Unmarshal(data, &list) != nil {
		return out
	}
	for _, m := range list.Modules {
		if m.Key != "" {
			out[m.Key] = filepath.Join(root, filepath.FromSlash(m.Dir))
		}
	}
	return out
}

// tfvars reads the variable values Terraform loads without being told to:
// terraform.tfvars and *.auto.tfvars, in that order.
func tfvars(dir string) (map[string]cty.Value, error) {
	out := map[string]cty.Value{}
	names := []string{"terraform.tfvars"}
	auto, _ := filepath.Glob(filepath.Join(dir, "*.auto.tfvars"))
	sort.Strings(auto)
	for _, a := range auto {
		names = append(names, filepath.Base(a))
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		f, diags := hclsyntax.ParseConfig(src, path, hcl.InitialPos)
		if diags.HasErrors() {
			return nil, fmt.Errorf("%s: %s", path, diags[0].Error())
		}
		for attr, a := range f.Body.(*hclsyntax.Body).Attributes {
			out[attr] = evalLiteral(a.Expr)
		}
	}
	return out, nil
}

// evalLiteral evaluates an expression that may not refer to anything.
func evalLiteral(e hcl.Expression) (v cty.Value) {
	defer func() {
		if recover() != nil {
			v = cty.DynamicVal
		}
	}()
	val, diags := e.Value(&hcl.EvalContext{Functions: functions})
	if diags.HasErrors() {
		return cty.DynamicVal
	}
	return val
}

// local evaluates a local value, once.
func (s *scope) local(name string) cty.Value {
	if v, ok := s.locals[name]; ok {
		return v
	}
	expr, ok := s.mod.locals[name]
	if !ok || s.busy[name] {
		return cty.DynamicVal
	}
	if s.busy == nil {
		s.busy, s.locals = map[string]bool{}, map[string]cty.Value{}
	}
	s.busy[name] = true
	v := s.eval(expr, nil)
	delete(s.busy, name)
	s.locals[name] = v
	return v
}

// eval evaluates an expression in this module instance. extra holds count
// and each for the block being expanded. Whatever cannot be decided from the
// files comes back as an unknown value.
func (s *scope) eval(expr hcl.Expression, extra map[string]cty.Value) (v cty.Value) {
	defer func() {
		if recover() != nil {
			v = cty.DynamicVal
		}
	}()
	vars := map[string]cty.Value{}
	locals := map[string]cty.Value{}
	for _, t := range expr.Variables() {
		root := t.RootName()
		switch root {
		case "var", "count", "each":
		case "local":
			if name, ok := secondName(t); ok {
				locals[name] = s.local(name)
			}
		default:
			// A resource, a data source, a module output, path, terraform,
			// self: not decided by the files.
			vars[root] = cty.DynamicVal
		}
	}
	vars["var"] = objectOrEmpty(s.vars)
	vars["local"] = objectOrEmpty(locals)
	for k, val := range extra {
		vars[k] = val
	}
	val, diags := expr.Value(&hcl.EvalContext{Variables: vars, Functions: functions})
	if diags.HasErrors() {
		return cty.DynamicVal
	}
	return val
}

func objectOrEmpty(m map[string]cty.Value) cty.Value {
	if len(m) == 0 {
		return cty.EmptyObjectVal
	}
	return cty.ObjectVal(m)
}

func secondName(t hcl.Traversal) (string, bool) {
	if len(t) < 2 {
		return "", false
	}
	if a, ok := t[1].(hcl.TraverseAttr); ok {
		return a.Name, true
	}
	return "", false
}

// indexed finds the references of the form type.name[key] whose key the
// files decide once count and each are known, such as
// aws_subnet.public[each.key]. It returns, per type.name, the index suffixes
// and how many such references there are.
func (s *scope) indexed(expr hcl.Expression, extra map[string]cty.Value) (suffixes map[string][]string, count map[string]int) {
	suffixes, count = map[string][]string{}, map[string]int{}
	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return
	}
	_ = hclsyntax.VisitAll(node, func(n hclsyntax.Node) hcl.Diagnostics {
		ix, ok := n.(*hclsyntax.IndexExpr)
		if !ok {
			return nil
		}
		coll, ok := ix.Collection.(*hclsyntax.ScopeTraversalExpr)
		if !ok || len(coll.Traversal) != 2 {
			return nil
		}
		name, ok := secondName(coll.Traversal)
		if !ok {
			return nil
		}
		addr := coll.Traversal.RootName() + "." + name
		count[addr]++
		key := s.eval(ix.Key, extra)
		if key.IsNull() || !key.IsWhollyKnown() {
			return nil
		}
		if suffix := indexSuffix(key); suffix != "" {
			suffixes[addr] = append(suffixes[addr], suffix)
		}
		return nil
	})
	return
}

// refs lists the resources an expression refers to, as addresses. A
// reference that cannot be followed is listed with plan.UnresolvedPrefix.
// extra holds count and each for the block the expression is in.
func (s *scope) refs(expr hcl.Expression, extra map[string]cty.Value, depth int) []string {
	suffixes, indexCount := s.indexed(expr, extra)
	bare := map[string]int{}
	for _, t := range expr.Variables() {
		if name, ok := secondName(t); ok && len(t) == 2 {
			bare[t.RootName()+"."+name]++
		}
	}
	seen := map[string]bool{}
	var out []string
	add := func(a string) {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	for _, t := range expr.Variables() {
		root := t.RootName()
		name, hasName := secondName(t)
		switch root {
		case "each":
			// each.value of a for_each over a resource is that resource.
			if ref, ok := extra[eachRef]; ok && hasName && name == "value" {
				add(s.prefix(ref.AsString()))
			}
		case "count", "path", "terraform", "self":
		case "var":
			switch {
			case !hasName:
				add(plan.UnresolvedPrefix + "var")
			case len(s.varRefs[name]) > 0:
				for _, r := range s.varRefs[name] {
					add(r)
				}
			case !s.vars[name].IsWhollyKnown():
				add(plan.UnresolvedPrefix + "var." + name)
			}
		case "local":
			e, ok := s.mod.locals[name]
			if !hasName || !ok || depth >= maxDepth {
				add(plan.UnresolvedPrefix + "local." + name)
				continue
			}
			inner := s.refs(e, nil, depth+1)
			if len(inner) == 0 && !s.local(name).IsWhollyKnown() {
				add(plan.UnresolvedPrefix + "local." + name)
			}
			for _, r := range inner {
				add(r)
			}
		case "module", "data":
			add(plan.UnresolvedPrefix + root + "." + name)
		default:
			if !hasName {
				add(plan.UnresolvedPrefix + root)
				continue
			}
			addr := root + "." + name
			// Every use of this resource in the expression is an index
			// with a decided key: the reference is to those instances.
			if n := indexCount[addr]; len(t) == 2 && n > 0 && n == bare[addr] && len(suffixes[addr]) == n {
				for _, suffix := range suffixes[addr] {
					add(s.prefix(addr + suffix))
				}
				continue
			}
			if len(t) > 2 {
				if ix, ok := t[2].(hcl.TraverseIndex); ok && ix.Key.IsKnown() {
					addr += indexSuffix(ix.Key)
				}
			}
			add(s.prefix(addr))
		}
	}
	sort.Strings(out)
	return out
}

func (s *scope) prefix(addr string) string {
	if s.addr == "" {
		return addr
	}
	return s.addr + "." + addr
}

func indexSuffix(key cty.Value) string {
	switch {
	case key.Type() == cty.Number:
		f, _ := key.AsBigFloat().Float64()
		return "[" + strconv.Itoa(int(f)) + "]"
	case key.Type() == cty.String:
		return "[" + strconv.Quote(key.AsString()) + "]"
	}
	return ""
}

// instance is one expansion of a block with count or for_each.
type instance struct {
	suffix  string // "", "[0]" or `["a"]`
	extra   map[string]cty.Value
	unknown bool // the number of instances is not decided by the files
}

// eachRef is the key under which an instance's extra values carry the
// address of the resource instance that each.value stands for, when the
// block has for_each = <another resource>.
const eachRef = "spofcheck_each_ref"

// instances expands the count or for_each of a block.
func (s *scope) instances(body *hclsyntax.Body) []instance {
	return s.instancesAt(body, 0)
}

// overResource expands for_each = type.name, where type.name is a resource
// of this module that itself has a for_each the files decide: one instance
// per instance of that resource, with the same keys.
func (s *scope) overResource(expr hcl.Expression, depth int) ([]instance, bool) {
	t, ok := expr.(*hclsyntax.ScopeTraversalExpr)
	if !ok || len(t.Traversal) != 2 || depth >= maxDepth {
		return nil, false
	}
	name, ok := secondName(t.Traversal)
	if !ok {
		return nil, false
	}
	typ := t.Traversal.RootName()
	for _, b := range s.mod.resources {
		if b.typ != typ || b.name != name {
			continue
		}
		if _, ok := b.body.Attributes["for_each"]; !ok {
			return nil, false
		}
		out := []instance{}
		for _, in := range s.instancesAt(b.body, depth+1) {
			each, ok := in.extra["each"]
			if in.unknown || !ok || !each.IsKnown() || !each.Type().IsObjectType() || !each.Type().HasAttribute("key") {
				return nil, false
			}
			out = append(out, instance{
				suffix: in.suffix,
				extra: map[string]cty.Value{
					"each":  cty.ObjectVal(map[string]cty.Value{"key": each.GetAttr("key"), "value": cty.DynamicVal}),
					eachRef: cty.StringVal(typ + "." + name + in.suffix),
				},
			})
		}
		return out, true
	}
	return nil, false
}

func (s *scope) instancesAt(body *hclsyntax.Body, depth int) []instance {
	if a, ok := body.Attributes["count"]; ok {
		v := s.eval(a.Expr, nil)
		if !v.IsKnown() || v.IsNull() || v.Type() != cty.Number {
			return []instance{{unknown: true, extra: map[string]cty.Value{"count": cty.DynamicVal}}}
		}
		f, _ := v.AsBigFloat().Float64()
		out := []instance{}
		for i := 0; i < int(f); i++ {
			out = append(out, instance{
				suffix: "[" + strconv.Itoa(i) + "]",
				extra:  map[string]cty.Value{"count": cty.ObjectVal(map[string]cty.Value{"index": cty.NumberIntVal(int64(i))})},
			})
		}
		return out
	}
	if a, ok := body.Attributes["for_each"]; ok {
		unknown := []instance{{unknown: true, extra: map[string]cty.Value{"each": cty.DynamicVal}}}
		if out, ok := s.overResource(a.Expr, depth); ok {
			return out
		}
		v := s.eval(a.Expr, nil)
		if !v.IsKnown() || v.IsNull() || !v.CanIterateElements() {
			return unknown
		}
		out := []instance{}
		for it := v.ElementIterator(); it.Next(); {
			k, val := it.Element()
			if v.Type().IsSetType() {
				k = val
			}
			if !k.IsKnown() || k.IsNull() || k.Type() != cty.String {
				return unknown
			}
			out = append(out, instance{
				suffix: "[" + strconv.Quote(k.AsString()) + "]",
				extra:  map[string]cty.Value{"each": cty.ObjectVal(map[string]cty.Value{"key": k, "value": val})},
			})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].suffix < out[j].suffix })
		return out
	}
	return []instance{{}}
}

// metaArguments are arguments of Terraform itself, not of the resource.
var metaArguments = map[string]bool{"count": true, "for_each": true, "depends_on": true, "provider": true}

// metaBlocks are blocks of Terraform itself.
var metaBlocks = map[string]bool{"lifecycle": true, "provisioner": true, "connection": true}

// expand adds the resources of this module instance, and of the modules it
// calls, to the result.
func (s *scope) expand() {
	for _, b := range s.mod.resources {
		for _, in := range s.instances(b.body) {
			r := plan.Resource{
				Address:      s.prefix(b.typ+"."+b.name) + in.suffix,
				Type:         b.typ,
				Name:         b.name,
				Module:       s.addr,
				Provider:     providerOf(b.typ),
				Refs:         map[string][]string{},
				Configured:   map[string]bool{},
				CountUnknown: in.unknown || s.unknownCount,
			}
			r.Values, r.Unknown = s.body(b.body, in.extra, "", &r, true)
			if r.Unknown == nil {
				r.Unknown = map[string]any{}
			}
			s.l.out.Resources = append(s.l.out.Resources, r)
		}
	}
	for _, c := range s.mod.calls {
		s.call(c)
	}
}

// body turns the arguments and nested blocks of a block into values, the
// way plan JSON presents them: a nested block is a list of objects.
func (s *scope) body(b *hclsyntax.Body, extra map[string]cty.Value, path string, r *plan.Resource, top bool) (vals, unk map[string]any) {
	vals, unk = map[string]any{}, map[string]any{}
	for name, a := range b.Attributes {
		if top && metaArguments[name] {
			continue
		}
		if top {
			r.Configured[name] = true
		}
		v := s.eval(a.Expr, extra)
		if !v.IsWhollyKnown() {
			if refs := s.refs(a.Expr, extra, 0); len(refs) > 0 {
				r.Refs[path+name] = refs
			}
		}
		val, u := toGo(v)
		switch {
		case u == true:
			unk[name] = true
		case v.IsNull():
			// Written as null: the same as leaving it out.
		default:
			vals[name] = val
			if u != nil {
				unk[name] = u
			}
		}
	}
	lists := map[string][]any{}
	unknowns := map[string][]any{}
	partly := map[string]bool{}
	for _, nb := range b.Blocks {
		if nb.Type == "dynamic" && len(nb.Labels) == 1 {
			// How many blocks it makes depends on its for_each.
			unk[nb.Labels[0]] = true
			if top {
				r.Configured[nb.Labels[0]] = true
			}
			continue
		}
		if top && metaBlocks[nb.Type] {
			continue
		}
		if top {
			r.Configured[nb.Type] = true
		}
		v, u := s.body(nb.Body, extra, path+nb.Type+".", r, false)
		lists[nb.Type] = append(lists[nb.Type], v)
		unknowns[nb.Type] = append(unknowns[nb.Type], u)
		if len(u) > 0 {
			partly[nb.Type] = true
		}
	}
	for name, l := range lists {
		if unk[name] == true {
			continue
		}
		vals[name] = l
		if partly[name] {
			unk[name] = unknowns[name]
		}
	}
	if len(unk) == 0 {
		unk = nil
	}
	return vals, unk
}

// toGo converts a value to what encoding/json would give, with a mirror
// that marks the unknown parts: true for a value that is unknown as a whole,
// a nested structure for one that is unknown in part, nil when all is known.
func toGo(v cty.Value) (val any, unknown any) {
	v, _ = v.Unmark()
	if !v.IsKnown() {
		return nil, true
	}
	if v.IsNull() {
		return nil, nil
	}
	t := v.Type()
	switch {
	case t == cty.String:
		return v.AsString(), nil
	case t == cty.Bool:
		return v.True(), nil
	case t == cty.Number:
		f, _ := v.AsBigFloat().Float64()
		return f, nil
	case t.IsListType() || t.IsSetType() || t.IsTupleType():
		list, marks := []any{}, []any{}
		partial := false
		for it := v.ElementIterator(); it.Next(); {
			_, e := it.Element()
			ev, eu := toGo(e)
			list = append(list, ev)
			if eu == nil {
				marks = append(marks, false)
			} else {
				marks = append(marks, eu)
				partial = true
			}
		}
		if partial {
			return list, marks
		}
		return list, nil
	case t.IsMapType() || t.IsObjectType():
		m, marks := map[string]any{}, map[string]any{}
		for it := v.ElementIterator(); it.Next(); {
			k, e := it.Element()
			ev, eu := toGo(e)
			if eu == true {
				marks[k.AsString()] = true
				continue
			}
			m[k.AsString()] = ev
			if eu != nil {
				marks[k.AsString()] = eu
			}
		}
		if len(marks) > 0 {
			return m, marks
		}
		return m, nil
	}
	return nil, true
}

// providerOf names the provider from the resource type, the way Terraform
// does when the resource names none.
func providerOf(typ string) string {
	prefix, _, _ := strings.Cut(typ, "_")
	return prefix
}

// callArguments are arguments of a module call that hand nothing to the
// module.
var callArguments = map[string]bool{"source": true, "version": true, "providers": true, "depends_on": true}

// fed reports whether a module call hands the module a resource of this
// project, or the output of another module, which may be one.
func (s *scope) fed(c *block) bool {
	for name, a := range c.body.Attributes {
		if callArguments[name] {
			continue
		}
		for _, ref := range s.refs(a.Expr, nil, 0) {
			if !strings.HasPrefix(ref, plan.UnresolvedPrefix) || strings.HasPrefix(ref, plan.UnresolvedPrefix+"module.") {
				return true
			}
		}
	}
	return false
}

// call expands one module call.
func (s *scope) call(c *block) {
	addr := s.prefix("module." + c.name)
	key := c.name
	if s.key != "" {
		key = s.key + "." + c.name
	}
	dir := ""
	if a, ok := c.body.Attributes["source"]; ok {
		if src, ok := localSource(s.eval(a.Expr, nil)); ok {
			dir = filepath.Join(s.mod.dir, src)
		}
	}
	if dir == "" {
		dir = s.l.installed[key]
	}
	var child *module
	if dir != "" && s.depth < maxDepth {
		child, _ = s.l.parse(dir)
	}
	if child == nil {
		s.l.out.Opaque = append(s.l.out.Opaque, addr)
		if s.fed(c) {
			if s.l.out.OpaqueFed == nil {
				s.l.out.OpaqueFed = map[string]bool{}
			}
			s.l.out.OpaqueFed[addr] = true
		}
		return
	}
	for _, in := range s.instances(c.body) {
		cs := &scope{
			l: s.l, mod: child, addr: addr + in.suffix, key: key, depth: s.depth + 1,
			vars: map[string]cty.Value{}, varRefs: map[string][]string{},
			unknownCount: s.unknownCount || in.unknown,
		}
		for name, v := range child.variables {
			a, given := c.body.Attributes[name]
			val := cty.NullVal(cty.DynamicPseudoType)
			if given {
				val = s.eval(a.Expr, in.extra)
				if !val.IsWhollyKnown() {
					cs.varRefs[name] = s.refs(a.Expr, in.extra, 0)
				}
			}
			switch {
			case v.sensitive:
				val = cty.DynamicVal
			case val.IsKnown() && val.IsNull() && v.def != nil:
				val = evalLiteral(v.def)
			case val.IsKnown() && val.IsNull():
				val = cty.DynamicVal
			}
			cs.vars[name] = val
		}
		cs.expand()
	}
}
