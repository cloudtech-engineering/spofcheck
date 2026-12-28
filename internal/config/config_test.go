package config

import (
	"strings"
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func known(id string) bool { return id == "SPOF-AWS-001" || id == "SPOF-GCP-007" }

func TestParse(t *testing.T) {
	c, err := Parse([]byte(`
ignore:
  - rule: spof-aws-001
    resource: aws_db_instance.dev_*
    reason: Dev database, accepted risk
severity:
  SPOF-GCP-007: low
`), known)
	if err != nil {
		t.Fatal(err)
	}
	if reason, ok := c.Ignored("SPOF-AWS-001", "", "aws_db_instance.dev_main"); !ok || reason != "Dev database, accepted risk" {
		t.Errorf("Ignored = %q, %v", reason, ok)
	}
	if _, ok := c.Ignored("SPOF-AWS-001", "", "aws_db_instance.orders"); ok {
		t.Error("orders must not be ignored")
	}
	if s, ok := c.SeverityFor("SPOF-GCP-007"); !ok || s != rules.Low {
		t.Errorf("SeverityFor = %v, %v", s, ok)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct{ name, yaml, want string }{
		{"no reason", "ignore:\n  - rule: SPOF-AWS-001\n    resource: a.b\n", "no reason"},
		{"no resource", "ignore:\n  - rule: SPOF-AWS-001\n    reason: x\n", "no resource"},
		{"no rule", "ignore:\n  - resource: a.b\n    reason: x\n", "no rule"},
		{"unknown rule", "ignore:\n  - rule: SPOF-AWS-999\n    resource: a.b\n    reason: x\n", "unknown rule"},
		{"unknown severity rule", "severity:\n  SPOF-XX-001: low\n", "unknown rule"},
		{"bad severity", "severity:\n  SPOF-AWS-001: urgent\n", "low, medium or high"},
		{"unknown key", "ignored: []\n", "valid top-level keys"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml), known)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestEmptyAndNil(t *testing.T) {
	c, err := Parse(nil, known)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Ignored("SPOF-AWS-001", "", "a.b"); ok {
		t.Error("empty config ignores nothing")
	}
	var none *Config
	if _, ok := none.Ignored("SPOF-AWS-001", "", "a.b"); ok {
		t.Error("nil config ignores nothing")
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, address string
		want             bool
	}{
		{"aws_db_instance.dev_*", "aws_db_instance.dev_main", true},
		{"aws_db_instance.dev_*", "aws_db_instance.orders", false},
		{"aws_db_instance.orders", "aws_db_instance.orders", true},
		{"*", "module.a.aws_db_instance.x[0]", true},
		{"module.dev.*", "module.dev.module.db.aws_db_instance.x", true},
		{"*.aws_db_instance.*", "module.a.aws_db_instance.x[\"k\"]", true},
		{"aws_s3_bucket.log?", "aws_s3_bucket.logs", true},
		{"aws_s3_bucket.log?", "aws_s3_bucket.log", false},
		{"", "a", false},
	}
	for _, tt := range tests {
		if got := Match(tt.pattern, tt.address); got != tt.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tt.pattern, tt.address, got, tt.want)
		}
	}
}

func TestIgnoreByStack(t *testing.T) {
	c, err := Parse([]byte("ignore:\n  - rule: SPOF-AWS-001\n    stack: aws/*-dev/*\n    resource: \"*\"\n    reason: Dev accounts are single-AZ on purpose\n"), known)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Ignored("SPOF-AWS-001", "aws/axoniq-dev/eu-central-1/db", "aws_db_instance.main"); !ok {
		t.Error("the dev stack must be ignored")
	}
	if _, ok := c.Ignored("SPOF-AWS-001", "aws/axoniq-prod/eu-central-1/db", "aws_db_instance.main"); ok {
		t.Error("the prod stack must not be ignored")
	}
	if _, ok := c.Ignored("SPOF-AWS-001", "", "aws_db_instance.main"); ok {
		t.Error("a single file has no stack name, so a stack pattern does not match it")
	}
}
