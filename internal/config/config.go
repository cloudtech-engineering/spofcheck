// Package config loads and validates .spofcheck.yaml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

// Ignore accepts a finding as a known risk.
type Ignore struct {
	Rule     string `yaml:"rule"`
	Resource string `yaml:"resource"`
	Reason   string `yaml:"reason"`
	// Stack limits the entry to inputs whose stack name matches this
	// pattern. It only matters when several files are scanned at once;
	// empty means every stack.
	Stack string `yaml:"stack"`
}

// Config is the content of .spofcheck.yaml.
type Config struct {
	Ignore   []Ignore          `yaml:"ignore"`
	Severity map[string]string `yaml:"severity"`

	severity map[string]rules.Severity
}

// Load reads and validates a config file. known reports whether a rule ID
// exists, so that a typo in the file is an error and not a silent no-op.
func Load(path string, known func(id string) bool) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read config file %s: %w", path, err)
	}
	c, err := Parse(data, known)
	if err != nil {
		return nil, fmt.Errorf("config file %s: %w", path, err)
	}
	return c, nil
}

// Parse validates config data.
func Parse(data []byte, known func(id string) bool) (*Config, error) {
	c := &Config{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%v (valid top-level keys are ignore and severity)", err)
	}
	for i := range c.Ignore {
		ig := &c.Ignore[i]
		ig.Rule = strings.ToUpper(strings.TrimSpace(ig.Rule))
		ig.Resource = strings.TrimSpace(ig.Resource)
		ig.Reason = strings.TrimSpace(ig.Reason)
		ig.Stack = strings.TrimSpace(ig.Stack)
		n := i + 1
		switch {
		case ig.Rule == "":
			return nil, fmt.Errorf("ignore entry %d has no rule: add the rule ID, for example rule: SPOF-AWS-001", n)
		case !known(ig.Rule):
			return nil, fmt.Errorf("ignore entry %d names unknown rule %s: run `spofcheck rules` for the list", n, ig.Rule)
		case ig.Resource == "":
			return nil, fmt.Errorf("ignore entry %d (%s) has no resource: add a resource address or a pattern such as aws_db_instance.dev_*", n, ig.Rule)
		case ig.Reason == "":
			return nil, fmt.Errorf("ignore entry %d (%s) has no reason: say why the risk is accepted, so it stays visible in the report", n, ig.Rule)
		}
	}
	c.severity = map[string]rules.Severity{}
	ids := make([]string, 0, len(c.Severity))
	for id := range c.Severity {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, raw := range ids {
		id := strings.ToUpper(strings.TrimSpace(raw))
		if !known(id) {
			return nil, fmt.Errorf("severity override names unknown rule %s: run `spofcheck rules` for the list", id)
		}
		sev, err := rules.ParseSeverity(c.Severity[raw])
		if err != nil {
			return nil, fmt.Errorf("severity override for %s: %v", id, err)
		}
		c.severity[id] = sev
	}
	return c, nil
}

// SeverityFor returns the overridden severity of a rule, if any.
func (c *Config) SeverityFor(id string) (rules.Severity, bool) {
	if c == nil {
		return 0, false
	}
	s, ok := c.severity[id]
	return s, ok
}

// Ignored returns the reason a finding is ignored, if it is. stack is the
// name of the input the resource came from, or "" for a single file.
func (c *Config) Ignored(ruleID, stack, address string) (reason string, ok bool) {
	if c == nil {
		return "", false
	}
	for _, ig := range c.Ignore {
		if ig.Rule == ruleID && Match(ig.Resource, address) && (ig.Stack == "" || Match(ig.Stack, stack)) {
			return ig.Reason, true
		}
	}
	return "", false
}

// Match reports whether address matches pattern. "*" matches any run of
// characters, including dots and brackets, and "?" matches one character.
func Match(pattern, address string) bool {
	p, s := []rune(pattern), []rune(address)
	pi, si, star, mark := 0, 0, -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}
