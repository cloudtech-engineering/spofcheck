package aws

import (
	"sort"
	"strconv"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const docs = "https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/"

// linkState says what is known about a reference from one resource to others.
type linkState int

const (
	// linkNone: the attribute is not set.
	linkNone linkState = iota
	// linkResolved: the attribute points at the returned resources.
	linkResolved
	// linkExternal: the attribute is a known literal that matches nothing in
	// the plan, so it points at something managed elsewhere.
	linkExternal
	// linkUnresolved: the target cannot be established from the plan.
	linkUnresolved
)

// follow resolves attribute attr of r to resources of type typ.
//
// A reference to a resource that uses count or for_each resolves to all of
// its instances, because the plan does not record which one is meant. Such a
// result is only accepted when r has as many sibling instances as there are
// candidates, which is the `x[count.index]` pattern: together the siblings
// then cover exactly the candidates. Anything else is unresolved.
func follow(all rules.Index, r rules.Resource, attr, typ string) ([]rules.Resource, linkState) {
	if len(r.Refs[attr]) > 0 {
		found, ok := all.Related(r, attr, typ)
		if !ok {
			return nil, linkUnresolved
		}
		if len(found) > 1 && siblings(all, r) != len(found) {
			return nil, linkUnresolved
		}
		return found, linkResolved
	}
	v, known, present := rules.GetString(r, attr)
	if !known {
		return nil, linkUnresolved
	}
	if !present || v == "" {
		return nil, linkNone
	}
	if found, ok := all.Related(r, attr, typ); ok {
		return found, linkResolved
	}
	return nil, linkExternal
}

// siblings counts the instances that share r's configuration block.
func siblings(all rules.Index, r rules.Resource) int {
	want := plan.ConfigAddress(r.Address)
	n := 0
	for _, o := range all.ByType(r.Type) {
		if plan.ConfigAddress(o.Address) == want {
			n++
		}
	}
	return n
}

func containsAddr(rs []rules.Resource, addr string) bool {
	for _, r := range rs {
		if r.Address == addr {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// countWord spells small numbers, as running text does.
func countWord(n int) string {
	words := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

// joinAnd joins items as "a", "a and b" or "a, b and c".
func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// isDBReplica reports whether an aws_db_instance is a read replica. Either
// attribute names the source it replicates from.
// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance#replicate_source_db-1
func isDBReplica(r rules.Resource) (replica bool, unknownAttr string) {
	for _, attr := range []string{"replicate_source_db", "replicate_source_db_cluster"} {
		src, known, present := rules.GetString(r, attr)
		if !known {
			// Unknown until apply but set from another resource: it is
			// configured, whatever the value turns out to be.
			if len(r.Refs[attr]) > 0 {
				return true, ""
			}
			return false, attr
		}
		if present && src != "" {
			return true, ""
		}
	}
	return false, ""
}
