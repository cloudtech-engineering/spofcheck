package aws

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

type (
	vals = map[string]any
	refs = map[string][]string
)

// res builds a resource; the type is taken from the address.
func res(addr string, values vals, r refs) plan.Resource {
	parts := strings.Split(plan.ConfigAddress(addr), ".")
	typ := parts[len(parts)-2]
	if values == nil {
		values = vals{}
	}
	return plan.Resource{Address: addr, Type: typ, Name: parts[len(parts)-1], Provider: "aws", Values: values, Refs: r}
}

// unknown marks attributes of r as unknown until apply.
func unknown(r plan.Resource, attrs ...string) plan.Resource {
	r.Unknown = vals{}
	for _, a := range attrs {
		r.Unknown[a] = true
	}
	return r
}

type ruleCase struct {
	name string
	r    plan.Resource
	rest []plan.Resource // other resources in the plan
	want rules.Status
	msg  string // substring the message must contain, when set
}

func runCases(t *testing.T, check func(rules.Resource, rules.Index) rules.Result, tests []ruleCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := check(tt.r, plan.NewIndex(append([]plan.Resource{tt.r}, tt.rest...)))
			if got.Status != tt.want {
				t.Fatalf("status = %v, want %v (%s)", got.Status, tt.want, got.Message)
			}
			if got.Status != rules.Pass && got.Message == "" {
				t.Error("fail and skip results need a message")
			}
			if tt.msg != "" && !strings.Contains(got.Message, tt.msg) {
				t.Errorf("message %q does not contain %q", got.Message, tt.msg)
			}
			if strings.ContainsAny(got.Message, "!\u2013\u2014") {
				t.Errorf("message %q breaks the tone rules", got.Message)
			}
		})
	}
}

func TestMetaText(t *testing.T) {
	for _, rule := range rules.All() {
		m := rule.Meta()
		if m.Provider != "aws" {
			continue
		}
		for _, s := range []string{m.Title, m.Rationale, m.Remediation} {
			if strings.ContainsAny(s, "!\u2013\u2014") {
				t.Errorf("%s: %q breaks the tone rules", m.ID, s)
			}
		}
		if strings.HasSuffix(m.Remediation, ".") {
			t.Errorf("%s: remediation ends with a full stop", m.ID)
		}
		if len(m.References) == 0 {
			t.Errorf("%s: no references", m.ID)
		}
	}
}
