package azure

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

type m = map[string]any

type ruleCase struct {
	name string
	r    plan.Resource
	want rules.Status
	// msg lists fragments the message must contain.
	msg []string
}

func runCases(t *testing.T, fn func(rules.Resource, rules.Index) rules.Result, all plan.Index, tests []ruleCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fn(tt.r, all)
			if got.Status != tt.want {
				t.Fatalf("status = %v, want %v (%s)", got.Status, tt.want, got.Message)
			}
			if got.Status != rules.Pass && got.Message == "" {
				t.Error("fail and skip results need a message")
			}
			if got.Status == rules.Fail && !strings.HasSuffix(got.Message, ".") {
				t.Errorf("fail message must end with a full stop: %q", got.Message)
			}
			for _, frag := range tt.msg {
				if !strings.Contains(got.Message, frag) {
					t.Errorf("message %q does not contain %q", got.Message, frag)
				}
			}
		})
	}
}

var none = plan.NewIndex(nil)
