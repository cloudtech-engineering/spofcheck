package score

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func val(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func TestCompute(t *testing.T) {
	c := func(cat rules.Category, sev rules.Severity, passed bool) Check {
		return Check{Category: cat, Severity: sev, Passed: passed}
	}
	tests := []struct {
		name            string
		checks          []Check
		overall, redund int
		data            int
	}{
		{"no checks", nil, -1, -1, -1},
		{"all pass", []Check{c(rules.Redundancy, rules.High, true), c(rules.DataProtection, rules.Low, true)}, 100, 100, 100},
		{"all fail", []Check{c(rules.Redundancy, rules.High, false)}, 0, 0, -1},
		{"weights", []Check{
			c(rules.Redundancy, rules.High, false),  // 0 of 5
			c(rules.Redundancy, rules.Medium, true), // 3 of 3
			c(rules.DataProtection, rules.Low, true),
		}, 44, 38, 100}, // overall 4/9, redundancy 3/8
		{"rounding", []Check{
			c(rules.Redundancy, rules.Low, true),
			c(rules.Redundancy, rules.Low, true),
			c(rules.Redundancy, rules.Low, false),
		}, 67, 67, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Compute(tt.checks)
			if got := val(s.Overall); got != tt.overall {
				t.Errorf("overall = %d, want %d", got, tt.overall)
			}
			if got := val(s.ByCategory[rules.Redundancy]); got != tt.redund {
				t.Errorf("redundancy = %d, want %d", got, tt.redund)
			}
			if got := val(s.ByCategory[rules.DataProtection]); got != tt.data {
				t.Errorf("data protection = %d, want %d", got, tt.data)
			}
			if got := val(s.ByCategory[rules.Capacity]); got != -1 {
				t.Errorf("capacity = %d, want n/a", got)
			}
		})
	}
}
