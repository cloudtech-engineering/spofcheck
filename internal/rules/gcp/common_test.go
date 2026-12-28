package gcp

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

type m = map[string]any

// block wraps attributes the way plan JSON represents a nested block.
func block(attrs m) []any { return []any{attrs} }

type ruleCase struct {
	name string
	r    plan.Resource
	want rules.Status
	// msg, when set, must appear in the result message.
	msg string
}

func runCases(t *testing.T, check func(rules.Resource, rules.Index) rules.Result, ix plan.Index, tests []ruleCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := check(tt.r, ix)
			if got.Status != tt.want {
				t.Errorf("status = %v, want %v (%s)", got.Status, tt.want, got.Message)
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

func TestIsZone(t *testing.T) {
	for loc, want := range map[string]bool{
		"europe-west1-b":            true,
		"us-central1-a":             true,
		"northamerica-northeast2-c": true,
		"europe-west1":              false,
		"us-central1":               false,
		"":                          false,
	} {
		if got := isZone(loc); got != want {
			t.Errorf("isZone(%q) = %v, want %v", loc, got, want)
		}
	}
}
