package rules

import (
	"strconv"
	"strings"
)

// Attribute paths are dot separated: "multi_az",
// "settings.backup_configuration.enabled". In plan JSON a nested block is a
// list of objects, so when a path crosses a list and the next segment is not
// a number, the first element is used. "settings.0.tier" and "settings.tier"
// are the same path.
//
// Every getter returns (value, known, present):
//
//	known   false  the value is unknown until apply, or marked sensitive.
//	               The rule must return Skip.
//	present false  the attribute is not set (missing, null, or inside a block
//	               that was omitted). The provider default applies, and the
//	               rule must state that default explicitly.
//
// Rules must not read r.Values with a bare type assertion.

func splitPath(path string) []string { return strings.Split(path, ".") }

// descend walks one path segment into v.
func descend(v any, seg string) (any, bool) {
	if list, isList := v.([]any); isList {
		if i, err := strconv.Atoi(seg); err == nil {
			if i < 0 || i >= len(list) {
				return nil, false
			}
			return list[i], true
		}
		if len(list) == 0 {
			return nil, false
		}
		v = list[0]
	}
	m, isMap := v.(map[string]any)
	if !isMap {
		return nil, false
	}
	next, exists := m[seg]
	return next, exists
}

func lookup(root map[string]any, path string) (any, bool) {
	var cur any = root
	for _, seg := range splitPath(path) {
		next, ok := descend(cur, seg)
		if !ok {
			return nil, false
		}
		cur = next
	}
	if cur == nil {
		return nil, false
	}
	return cur, true
}

// marked reports whether path, or any of its parents, is set to true in a
// mirror tree such as after_unknown. With deep set, a container that holds a
// true leaf anywhere below the path also counts.
func marked(root map[string]any, path string, deep bool) bool {
	if root == nil {
		return false
	}
	var cur any = root
	for _, seg := range splitPath(path) {
		if b, isBool := cur.(bool); isBool {
			return b
		}
		next, ok := descend(cur, seg)
		if !ok {
			return false
		}
		cur = next
	}
	if b, isBool := cur.(bool); isBool {
		return b
	}
	return deep && anyTrue(cur)
}

func anyTrue(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case []any:
		for _, e := range t {
			if anyTrue(e) {
				return true
			}
		}
	case map[string]any:
		for _, e := range t {
			if anyTrue(e) {
				return true
			}
		}
	}
	return false
}

func get(r Resource, path string, deep bool) (value any, known, present bool) {
	if marked(r.Unknown, path, deep) || marked(r.Sensitive, path, deep) {
		return nil, false, false
	}
	v, ok := lookup(r.Values, path)
	return v, true, ok
}

// GetBool reads a boolean attribute.
func GetBool(r Resource, path string) (value, known, present bool) {
	v, known, present := get(r, path, false)
	switch b := v.(type) {
	case bool:
		return b, known, present
	case string:
		// Terraform converts "true" and "false", and code input has no
		// provider schema to do it.
		if b == "true" || b == "false" {
			return b == "true", known, present
		}
	}
	return false, known, false
}

// GetString reads a string attribute.
func GetString(r Resource, path string) (value string, known, present bool) {
	v, known, present := get(r, path, false)
	switch s := v.(type) {
	case string:
		return s, known, present
	case float64:
		// A number where the provider expects a string (replicas = 1):
		// Terraform converts it, and code input has no schema to do it.
		return strconv.FormatFloat(s, 'f', -1, 64), known, present
	case bool:
		return strconv.FormatBool(s), known, present
	}
	return "", known, false
}

// GetInt reads a whole-number attribute. Numbers given as strings ("2") are
// accepted, because some providers type them that way.
func GetInt(r Resource, path string) (value int, known, present bool) {
	v, known, present := get(r, path, false)
	if !present {
		return 0, known, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), known, true
	case int:
		return n, known, true
	case string:
		if i, err := strconv.Atoi(n); err == nil {
			return i, known, true
		}
	}
	return 0, known, false
}

// GetList reads a list or set attribute. It is unknown when the list itself
// or any of its elements is unknown.
func GetList(r Resource, path string) (value []any, known, present bool) {
	v, known, present := get(r, path, true)
	l, isList := v.([]any)
	return l, known, present && isList
}

// GetStrings reads a list or set of strings.
func GetStrings(r Resource, path string) (value []string, known, present bool) {
	l, known, present := GetList(r, path)
	if !present {
		return nil, known, false
	}
	for _, e := range l {
		if s, isStr := e.(string); isStr {
			value = append(value, s)
		}
	}
	return value, known, true
}

// HasBlock reports whether a nested block is present with at least one
// entry. A block that is omitted is an empty list or a missing key in plan
// JSON; both count as absent. known is false when the block as a whole is
// unknown until apply, which is the case for blocks the provider computes.
func HasBlock(r Resource, path string) (has, known bool) {
	v, known, present := get(r, path, false)
	if !known {
		return false, false
	}
	if !present {
		return false, true
	}
	switch t := v.(type) {
	case []any:
		return len(t) > 0, true
	case map[string]any:
		return len(t) > 0, true
	}
	return false, true
}

// OmittedInConfig reports whether the configuration is available and does
// not set the top-level argument attr at all.
//
// It exists for arguments the provider computes when they are left out: on a
// resource being created they are "unknown until apply" in the plan, although
// nobody wrote them and the service default will apply. A rule may use this
// to treat such a value as the default instead of skipping, but only when the
// service default is documented and certain. Do not use it for nested blocks:
// a dynamic block does not appear in the configuration's expressions.
func OmittedInConfig(r Resource, attr string) bool {
	return r.Configured != nil && !r.Configured[attr]
}
