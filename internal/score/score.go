// Package score computes the resilience score.
package score

import (
	"math"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

// Check is one evaluated check that counts towards the score. Skipped checks
// and ignored findings are not passed in.
type Check struct {
	Category rules.Category
	Severity rules.Severity
	Passed   bool
}

// Score holds the overall and per-category scores, 0 to 100. A nil value
// means no checks applied.
type Score struct {
	Overall    *int
	ByCategory map[rules.Category]*int
}

// Compute returns 100 x weighted passes / (weighted passes + weighted fails),
// with weights High = 5, Medium = 3, Low = 1.
func Compute(checks []Check) Score {
	type tally struct{ pass, total int }
	var all tally
	per := map[rules.Category]*tally{}
	for _, c := range checks {
		w := c.Severity.Weight()
		t := per[c.Category]
		if t == nil {
			t = &tally{}
			per[c.Category] = t
		}
		t.total += w
		all.total += w
		if c.Passed {
			t.pass += w
			all.pass += w
		}
	}
	pct := func(t tally) *int {
		if t.total == 0 {
			return nil
		}
		v := int(math.Round(100 * float64(t.pass) / float64(t.total)))
		return &v
	}
	s := Score{Overall: pct(all), ByCategory: map[rules.Category]*int{}}
	for _, cat := range rules.Categories {
		if t := per[cat]; t != nil {
			s.ByCategory[cat] = pct(*t)
		} else {
			s.ByCategory[cat] = nil
		}
	}
	return s
}
