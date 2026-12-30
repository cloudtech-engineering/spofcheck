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
	subject Resource
	opaque  []string
	fed     map[string]bool
	why     string
}

// Watch returns an index that notes when a lookup touches something the
// input does not fully describe: a resource with an undecided count or
// for_each, or a list of resources while a module could not be read. why
// returns the first such note, or "" when every answer was complete.
//
// The engine uses it for code input: a rule that fails after an incomplete
// answer has not established anything, and is reported as skipped.
//
// subject is the resource being checked. Two things are known not to bear
// on it, and are not noted:
//
//   - a resource with an undecided count that is about another resource of
//     the subject's type (a versioning resource for another bucket);
//   - when the lookup is for resources of another type than the subject's,
//     an unread module that is handed no resource (fed is false for it): it
//     has nothing to attach to the subject. A lookup of the subject's own
//     type counts its peers, and any unread module may hold some.
func (ix Index) Watch(subject Resource, opaque []string, fed map[string]bool) (watched Index, why func() string) {
	w := &watch{subject: subject, opaque: opaque, fed: fed}
	ix.watch = w
	return ix, func() string { return w.why }
}

// resourceType returns the resource type in an address.
func resourceType(addr string) string {
	parts := splitAddress(addr)
	if len(parts) < 2 {
		return ""
	}
	return stripIndex(parts[len(parts)-2])
}

// aboutAnother reports whether r, a resource of another type than the
// subject, points at resources of the subject's type and at none that is
// the subject. An unresolved reference could be to anything.
func (w *watch) aboutAnother(r Resource) bool {
	if r.Type == w.subject.Type {
		return false
	}
	me := ConfigAddress(w.subject.Address)
	others := false
	for _, refs := range r.Refs {
		for _, ref := range refs {
			switch {
			case strings.HasPrefix(ref, UnresolvedPrefix), ConfigAddress(ref) == me:
				return false
			case resourceType(ref) == w.subject.Type:
				others = true
			}
		}
	}
	return others
}

// note records the first reason an answer may be incomplete. typ is the
// type that was listed, "" for a lookup that lists nothing; from is the
// resource a link was followed from, if any.
func (ix Index) note(listing bool, typ string, from *Resource, rs ...Resource) {
	w := ix.watch
	if w == nil || w.why != "" {
		return
	}
	for _, r := range rs {
		if !r.CountUnknown {
			continue
		}
		if listing && w.aboutAnother(r) {
			continue
		}
		// Followed from something else to another resource of the
		// subject's type: that one is not the subject.
		if from != nil && from.Address != w.subject.Address && r.Type == w.subject.Type &&
			ConfigAddress(r.Address) != ConfigAddress(w.subject.Address) {
			continue
		}
		w.why = "the code does not decide how many instances of " + ConfigAddress(r.Address) + " there are (count or for_each)"
		return
	}
	if !listing {
		return
	}
	for _, m := range w.opaque {
		if typ == "" || typ == w.subject.Type || w.fed[m] {
			w.why = m + " could not be read, and it may hold resources this check depends on"
			return
		}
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
	ix.note(true, "", nil, ix.all...)
	return ix.all
}

// ByType returns the resources of one type, sorted by address.
func (ix Index) ByType(typ string) []Resource {
	out := make([]Resource, 0, len(ix.byType[typ]))
	for _, i := range ix.byType[typ] {
		out = append(out, ix.all[i])
	}
	ix.note(true, typ, nil, out...)
	return out
}

// ByAddress returns the resource with this exact address.
func (ix Index) ByAddress(addr string) (Resource, bool) {
	i, ok := ix.byAddr[addr]
	if !ok {
		return Resource{}, false
	}
	ix.note(false, "", nil, ix.all[i])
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
	defer func() { ix.note(false, "", &r, found...) }()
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
