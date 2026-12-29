package plan

import "strings"

// Index gives rules read-only lookup of every resource in the plan.
type Index struct {
	all      []Resource
	byAddr   map[string]int
	byType   map[string][]int
	byConfig map[string][]int
	watch    *watch
}

// watch records why an answer the index gave may be incomplete.
type watch struct {
	opaque []string
	why    string
}

// Watch returns an index that notes when a lookup touches something the
// input does not fully describe: a resource with an undecided count or
// for_each, or a list of resources while a module could not be read. why
// returns the first such note, or "" when every answer was complete.
//
// The engine uses it for code input: a rule that fails after an incomplete
// answer has not established anything, and is reported as skipped.
func (ix Index) Watch(opaque []string) (watched Index, why func() string) {
	w := &watch{opaque: opaque}
	ix.watch = w
	return ix, func() string { return w.why }
}

func (ix Index) note(listing bool, rs ...Resource) {
	if ix.watch == nil || ix.watch.why != "" {
		return
	}
	for _, r := range rs {
		if r.CountUnknown {
			ix.watch.why = "the code does not decide how many instances of " + ConfigAddress(r.Address) + " there are (count or for_each)"
			return
		}
	}
	if listing && len(ix.watch.opaque) > 0 {
		ix.watch.why = ix.watch.opaque[0] + " could not be read, and it may hold resources this check depends on"
	}
}

// NewIndex builds an Index over rs.
func NewIndex(rs []Resource) Index {
	ix := Index{all: rs, byAddr: map[string]int{}, byType: map[string][]int{}, byConfig: map[string][]int{}}
	for i, r := range rs {
		ix.byAddr[r.Address] = i
		ix.byType[r.Type] = append(ix.byType[r.Type], i)
		ca := ConfigAddress(r.Address)
		ix.byConfig[ca] = append(ix.byConfig[ca], i)
	}
	return ix
}

// All returns every resource, sorted by address.
func (ix Index) All() []Resource {
	ix.note(true, ix.all...)
	return ix.all
}

// ByType returns the resources of one type, sorted by address.
func (ix Index) ByType(typ string) []Resource {
	out := make([]Resource, 0, len(ix.byType[typ]))
	for _, i := range ix.byType[typ] {
		out = append(out, ix.all[i])
	}
	ix.note(true, out...)
	return out
}

// ByAddress returns the resource with this exact address.
func (ix Index) ByAddress(addr string) (Resource, bool) {
	i, ok := ix.byAddr[addr]
	if !ok {
		return Resource{}, false
	}
	ix.note(false, ix.all[i])
	return ix.all[i], true
}

// Related follows attribute attr of r to the resources of type typ it points
// at. It first uses the references recorded in the configuration; when there
// are none (state input, or a literal ID) it matches the known value against
// the "id" of resources of that type.
//
// ok is false when the relationship cannot be established with confidence:
// the attribute refers to a variable, local, module output or data source, or
// to something that is not in the plan. Rules must return Skip in that case.
func (ix Index) Related(r Resource, attr, typ string) (found []Resource, ok bool) {
	defer func() { ix.note(false, found...) }()
	refs := r.Refs[attr]
	if len(refs) > 0 {
		complete := true
		seen := map[string]bool{}
		for _, ref := range refs {
			if strings.HasPrefix(ref, UnresolvedPrefix) {
				complete = false
				continue
			}
			var idxs []int
			if i, exact := ix.byAddr[ref]; exact {
				idxs = []int{i}
			} else {
				idxs = ix.byConfig[ConfigAddress(ref)]
			}
			for _, i := range idxs {
				if ix.all[i].Type != typ || seen[ix.all[i].Address] {
					continue
				}
				seen[ix.all[i].Address] = true
				found = append(found, ix.all[i])
			}
		}
		return found, complete && len(found) > 0
	}

	want := map[string]bool{}
	switch v := r.Values[attr].(type) {
	case string:
		if v != "" {
			want[v] = true
		}
	case []any:
		for _, e := range v {
			if s, isStr := e.(string); isStr && s != "" {
				want[s] = true
			}
		}
	}
	if len(want) == 0 {
		return nil, false
	}
	matched := map[string]bool{}
	for _, i := range ix.byType[typ] {
		id, _ := ix.all[i].Values["id"].(string)
		if id != "" && want[id] {
			matched[id] = true
			found = append(found, ix.all[i])
		}
	}
	return found, len(matched) == len(want)
}
