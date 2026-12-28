package plan

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// rawState is the native Terraform state file (terraform.tfstate, or what
// `terraform state pull` prints), format version 4. It is a different format
// from `terraform show -json`.
type rawState struct {
	Version          int                `json:"version"`
	TerraformVersion string             `json:"terraform_version"`
	Resources        []rawStateResource `json:"resources"`
}

type rawStateResource struct {
	Module    string             `json:"module"`
	Mode      string             `json:"mode"`
	Type      string             `json:"type"`
	Name      string             `json:"name"`
	Provider  string             `json:"provider"`
	Instances []rawStateInstance `json:"instances"`
}

type rawStateInstance struct {
	IndexKey            any             `json:"index_key"`
	Attributes          map[string]any  `json:"attributes"`
	SensitiveAttributes json.RawMessage `json:"sensitive_attributes"`
}

// isRawState reports whether the top-level keys look like a native state
// file rather than `terraform show -json` output.
func isRawState(probe map[string]json.RawMessage) bool {
	_, hasVersion := probe["version"]
	_, hasFormat := probe["format_version"]
	_, hasLineage := probe["lineage"]
	_, hasSerial := probe["serial"]
	_, hasResources := probe["resources"]
	return hasVersion && !hasFormat && (hasLineage || hasSerial || hasResources)
}

func loadRawState(data []byte) (*Plan, error) {
	var s rawState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotPlan, err)
	}
	if s.Version != 4 {
		return nil, fmt.Errorf("%w: state file format version %d is not supported (only version 4, written by Terraform 0.12 and later); "+
			"convert it with `terraform show -json > state.json`", ErrNotPlan, s.Version)
	}
	out := &Plan{Kind: "state", TerraformVersion: s.TerraformVersion}
	for _, res := range s.Resources {
		if res.Mode != "managed" {
			continue
		}
		for _, inst := range res.Instances {
			addr := res.Type + "." + res.Name + indexSuffix(inst.IndexKey)
			if res.Module != "" {
				addr = res.Module + "." + addr
			}
			r := Resource{
				Address:   addr,
				Type:      res.Type,
				Name:      res.Name,
				Module:    res.Module,
				Provider:  rawProviderName(res.Provider, res.Type),
				Values:    inst.Attributes,
				Sensitive: sensitiveTree(inst.SensitiveAttributes),
			}
			if r.Values == nil {
				r.Values = map[string]any{}
			}
			out.Resources = append(out.Resources, r)
		}
	}
	sortResources(out.Resources)
	return out, nil
}

func indexSuffix(key any) string {
	switch k := key.(type) {
	case nil:
		return ""
	case float64:
		return "[" + strconv.Itoa(int(k)) + "]"
	case string:
		return "[" + strconv.Quote(k) + "]"
	}
	return fmt.Sprintf("[%v]", key)
}

var rawProviderRe = regexp.MustCompile(`provider\["([^"]+)"\]`)

// rawProviderName reads `provider["registry.terraform.io/hashicorp/aws"]`,
// optionally with a module prefix and an alias, and the older `provider.aws`.
func rawProviderName(s, typ string) string {
	if m := rawProviderRe.FindStringSubmatch(s); m != nil {
		return providerName(m[1], typ)
	}
	if _, rest, found := strings.Cut(s, "provider."); found {
		name, _, _ := strings.Cut(rest, ".")
		return providerName(name, typ)
	}
	return providerName("", typ)
}

// sensitiveTree turns the state's list of sensitive attribute paths into the
// same mirror shape the plan uses for after_sensitive: a true leaf marks a
// sensitive value.
func sensitiveTree(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	type step struct {
		Type  string `json:"type"`
		Value any    `json:"value"`
	}
	var paths [][]step
	if err := json.Unmarshal(raw, &paths); err != nil || len(paths) == 0 {
		return nil
	}
	root := map[string]any{}
	for _, path := range paths {
		if len(path) == 0 {
			continue
		}
		// A path with a step this code cannot place marks the whole
		// top-level attribute: hiding too much is the safe side.
		name, ok := path[0].Value.(string)
		if !ok || path[0].Type != "get_attr" {
			continue
		}
		root[name] = markPath(root[name], path[1:], func(s step) (string, int, bool) {
			switch v := s.Value.(type) {
			case string:
				if s.Type == "get_attr" {
					return v, -1, true
				}
			case float64:
				if s.Type == "index" {
					return "", int(v), true
				}
			case map[string]any:
				// index steps are encoded as {"value": 0, "type": "number"}
				if n, isNum := v["value"].(float64); isNum && s.Type == "index" {
					return "", int(n), true
				}
			}
			return "", 0, false
		})
	}
	if len(root) == 0 {
		return nil
	}
	return root
}

func markPath[S any](cur any, rest []S, decode func(S) (key string, index int, ok bool)) any {
	if b, isBool := cur.(bool); isBool && b {
		return true
	}
	if len(rest) == 0 {
		return true
	}
	key, index, ok := decode(rest[0])
	if !ok {
		return true
	}
	if index >= 0 {
		list, _ := cur.([]any)
		for len(list) <= index {
			list = append(list, false)
		}
		var child any
		if b, isBool := list[index].(bool); !isBool || b {
			child = list[index]
		}
		list[index] = markPath(child, rest[1:], decode)
		return list
	}
	m, _ := cur.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	m[key] = markPath(m[key], rest[1:], decode)
	return m
}
