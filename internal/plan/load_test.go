package plan

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const planJSON = `{
  "format_version": "1.2",
  "terraform_version": "1.9.0",
  "planned_values": {"root_module": {
    "resources": [
      {"address": "aws_nat_gateway.main", "mode": "managed", "type": "aws_nat_gateway", "name": "main",
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"connectivity_type": "public"}},
      {"address": "aws_subnet.private[0]", "mode": "managed", "type": "aws_subnet", "name": "private", "index": 0,
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"availability_zone": "eu-west-1a"}},
      {"address": "aws_subnet.private[1]", "mode": "managed", "type": "aws_subnet", "name": "private", "index": 1,
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"availability_zone": "eu-west-1b"}},
      {"address": "data.aws_region.current", "mode": "data", "type": "aws_region", "name": "current",
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"name": "eu-west-1"}},
      {"address": "google_sql_database_instance.beta", "mode": "managed", "type": "google_sql_database_instance", "name": "beta",
       "provider_name": "registry.terraform.io/hashicorp/google-beta", "values": {"root_password": "s3cret"},
       "sensitive_values": {"root_password": true}}
    ],
    "child_modules": [{
      "address": "module.db[\"eu.west\"]",
      "resources": [
        {"address": "module.db[\"eu.west\"].aws_db_instance.main", "mode": "managed", "type": "aws_db_instance", "name": "main",
         "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"multi_az": false}}
      ],
      "child_modules": [{
        "address": "module.db[\"eu.west\"].module.replica",
        "resources": [
          {"address": "module.db[\"eu.west\"].module.replica.aws_db_instance.r", "mode": "managed", "type": "aws_db_instance", "name": "r",
           "provider_name": "registry.terraform.io/hashicorp/aws", "values": {}}
        ]
      }]
    }]
  }},
  "resource_changes": [
    {"address": "aws_nat_gateway.main", "mode": "managed", "type": "aws_nat_gateway", "name": "main",
     "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "subnet_id": true}, "after_sensitive": {}}},
    {"address": "aws_s3_bucket.old", "mode": "managed", "type": "aws_s3_bucket", "name": "old",
     "change": {"actions": ["delete"], "after": null, "after_unknown": {}, "after_sensitive": false}},
    {"address": "google_sql_database_instance.beta", "mode": "managed", "type": "google_sql_database_instance", "name": "beta",
     "change": {"actions": ["create"], "after": {}, "after_unknown": {}, "after_sensitive": {"root_password": true}}},
    {"address": "module.db[\"eu.west\"].module.replica.aws_db_instance.r", "mode": "managed", "type": "aws_db_instance", "name": "r",
     "change": {"actions": ["create"], "after": {}, "after_unknown": {"multi_az": true}, "after_sensitive": {}}}
  ],
  "configuration": {"root_module": {
    "resources": [
      {"address": "aws_nat_gateway.main", "mode": "managed", "type": "aws_nat_gateway", "name": "main",
       "expressions": {
         "subnet_id": {"references": ["aws_subnet.private[0].id", "aws_subnet.private[0]", "aws_subnet.private"]},
         "allocation_id": {"references": ["var.eip_id"]},
         "tags": {"constant_value": {"a": "b"}}
       }},
      {"address": "aws_subnet.private", "mode": "managed", "type": "aws_subnet", "name": "private",
       "expressions": {"availability_zone": {"references": ["count.index", "local.zones"]}}}
    ],
    "module_calls": {"db": {"source": "./db", "module": {
      "resources": [
        {"address": "aws_db_instance.main", "mode": "managed", "type": "aws_db_instance", "name": "main",
         "expressions": {"db_subnet_group_name": {"references": ["aws_db_subnet_group.main.name", "aws_db_subnet_group.main"]},
                         "timeouts": {"create": {"constant_value": "1h"}},
                         "blue_green_update": [{"enabled": {"references": ["aws_ssm_parameter.flag.value", "aws_ssm_parameter.flag"]}}]}}
      ]
    }}}
  }}
}`

func mustLoad(t *testing.T, data string) *Plan {
	t.Helper()
	p, err := Load([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func byAddr(t *testing.T, p *Plan, addr string) Resource {
	t.Helper()
	for _, r := range p.Resources {
		if r.Address == addr {
			return r
		}
	}
	t.Fatalf("resource %s not found", addr)
	return Resource{}
}

func TestLoadPlan(t *testing.T) {
	p := mustLoad(t, planJSON)
	if p.Kind != "plan" || p.TerraformVersion != "1.9.0" {
		t.Errorf("Kind = %q, version = %q", p.Kind, p.TerraformVersion)
	}
	var addrs []string
	for _, r := range p.Resources {
		addrs = append(addrs, r.Address)
	}
	want := []string{
		"aws_nat_gateway.main",
		"aws_subnet.private[0]",
		"aws_subnet.private[1]",
		"google_sql_database_instance.beta",
		`module.db["eu.west"].aws_db_instance.main`,
		`module.db["eu.west"].module.replica.aws_db_instance.r`,
	}
	if diff := cmp.Diff(want, addrs); diff != "" {
		t.Errorf("addresses (data sources and deleted resources must be left out), -want +got:\n%s", diff)
	}

	nat := byAddr(t, p, "aws_nat_gateway.main")
	if nat.Provider != "aws" || nat.Type != "aws_nat_gateway" || nat.Module != "" {
		t.Errorf("nat = %+v", nat)
	}
	if nat.Unknown["subnet_id"] != true {
		t.Error("after_unknown not attached")
	}
	wantRefs := map[string][]string{
		"subnet_id":     {"aws_subnet.private[0]"},
		"allocation_id": {UnresolvedPrefix + "var.eip_id"},
	}
	if diff := cmp.Diff(wantRefs, nat.Refs); diff != "" {
		t.Errorf("refs, -want +got:\n%s", diff)
	}

	if diff := cmp.Diff(map[string]bool{"subnet_id": true, "allocation_id": true, "tags": true}, nat.Configured); diff != "" {
		t.Errorf("configured arguments, -want +got:\n%s", diff)
	}
	if byAddr(t, p, "google_sql_database_instance.beta").Configured != nil {
		t.Error("a resource without a configuration block must have a nil Configured")
	}

	subnet := byAddr(t, p, "aws_subnet.private[1]")
	if diff := cmp.Diff(map[string][]string{"availability_zone": {UnresolvedPrefix + "local.zones"}}, subnet.Refs); diff != "" {
		t.Errorf("subnet refs (count.index is not a reference to a resource), -want +got:\n%s", diff)
	}

	db := byAddr(t, p, `module.db["eu.west"].aws_db_instance.main`)
	if db.Module != `module.db["eu.west"]` {
		t.Errorf("Module = %q", db.Module)
	}
	wantDB := map[string][]string{
		"db_subnet_group_name":      {`module.db["eu.west"].aws_db_subnet_group.main`},
		"blue_green_update.enabled": {`module.db["eu.west"].aws_ssm_parameter.flag`},
	}
	if diff := cmp.Diff(wantDB, db.Refs); diff != "" {
		t.Errorf("module refs must be absolute and nested blocks flattened, -want +got:\n%s", diff)
	}

	nested := byAddr(t, p, `module.db["eu.west"].module.replica.aws_db_instance.r`)
	if nested.Module != `module.db["eu.west"].module.replica` || nested.Unknown["multi_az"] != true {
		t.Errorf("nested = %+v", nested)
	}

	beta := byAddr(t, p, "google_sql_database_instance.beta")
	if beta.Provider != "google" {
		t.Errorf("google-beta must map to google, got %q", beta.Provider)
	}
	if beta.Sensitive["root_password"] != true {
		t.Error("after_sensitive not attached")
	}
}

const stateJSON = `{
  "format_version": "1.0",
  "terraform_version": "1.9.0",
  "values": {"root_module": {
    "resources": [
      {"address": "aws_db_instance.main", "mode": "managed", "type": "aws_db_instance", "name": "main",
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"multi_az": true, "password": "x"},
       "sensitive_values": {"password": true}},
      {"address": "data.aws_caller_identity.me", "mode": "data", "type": "aws_caller_identity", "name": "me",
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {}}
    ],
    "child_modules": [{"address": "module.net", "resources": [
      {"address": "module.net.aws_nat_gateway.a", "mode": "managed", "type": "aws_nat_gateway", "name": "a",
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"id": "nat-1", "subnet_id": "subnet-1"}},
      {"address": "module.net.aws_subnet.a", "mode": "managed", "type": "aws_subnet", "name": "a",
       "provider_name": "registry.terraform.io/hashicorp/aws", "values": {"id": "subnet-1"}}
    ]}]
  }}
}`

func TestLoadState(t *testing.T) {
	p := mustLoad(t, stateJSON)
	if p.Kind != "state" || len(p.Resources) != 3 {
		t.Fatalf("Kind = %q, %d resources", p.Kind, len(p.Resources))
	}
	db := byAddr(t, p, "aws_db_instance.main")
	if db.Unknown != nil {
		t.Error("nothing is unknown in a state")
	}
	if db.Sensitive["password"] != true {
		t.Error("sensitive_values not attached")
	}

	// Without configuration, relationships are found by matching IDs.
	ix := NewIndex(p.Resources)
	found, ok := ix.Related(byAddr(t, p, "module.net.aws_nat_gateway.a"), "subnet_id", "aws_subnet")
	if !ok || len(found) != 1 || found[0].Address != "module.net.aws_subnet.a" {
		t.Errorf("Related by id = %v, %v", found, ok)
	}
}

func TestRelated(t *testing.T) {
	p := mustLoad(t, planJSON)
	ix := NewIndex(p.Resources)
	nat := byAddr(t, p, "aws_nat_gateway.main")

	found, ok := ix.Related(nat, "subnet_id", "aws_subnet")
	if !ok || len(found) != 1 || found[0].Address != "aws_subnet.private[0]" {
		t.Errorf("Related(subnet_id) = %v, %v", found, ok)
	}
	if _, ok := ix.Related(nat, "allocation_id", "aws_eip"); ok {
		t.Error("a reference to a variable cannot be resolved")
	}
	if _, ok := ix.Related(nat, "no_such_attribute", "aws_subnet"); ok {
		t.Error("an attribute without a reference or value cannot be resolved")
	}

	// A reference without an index means every instance.
	all := Resource{Refs: map[string][]string{"subnet_ids": {"aws_subnet.private"}}}
	found, ok = ix.Related(all, "subnet_ids", "aws_subnet")
	if !ok || len(found) != 2 {
		t.Errorf("Related(all instances) = %v, %v", found, ok)
	}

	// A literal ID that matches nothing in the plan is not resolved.
	lit := Resource{Values: map[string]any{"subnet_id": "subnet-elsewhere"}}
	if _, ok := ix.Related(lit, "subnet_id", "aws_subnet"); ok {
		t.Error("an ID outside the plan cannot be resolved")
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct{ name, in string }{
		{"empty", ""},
		{"binary plan", "PK\x03\x04 not json"},
		{"truncated", planJSON[:len(planJSON)/2]},
		{"some other json", `{"hello": "world"}`},
		{"a list", `[1, 2]`},
		{"wrong types", `{"planned_values": "nope"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load([]byte(tt.in))
			if !errors.Is(err, ErrNotPlan) {
				t.Fatalf("error = %v, want ErrNotPlan", err)
			}
			if tt.name != "wrong types" && !strings.Contains(err.Error(), "terraform show -json") {
				t.Errorf("error does not say how to produce valid input: %v", err)
			}
		})
	}
}

func TestLoadEmptyPlan(t *testing.T) {
	for _, in := range []string{
		`{"format_version": "1.2", "terraform_version": "1.9.0"}`,
		`{"format_version": "1.2", "planned_values": {"root_module": {}}}`,
		`{"format_version": "1.0", "values": {"root_module": {}}}`,
	} {
		p, err := Load([]byte(in))
		if err != nil || len(p.Resources) != 0 {
			t.Errorf("Load(%s) = %v, %v", in, p, err)
		}
	}
}

func TestConfigAddress(t *testing.T) {
	tests := map[string]string{
		"aws_subnet.a":                         "aws_subnet.a",
		"aws_subnet.a[0]":                      "aws_subnet.a",
		`module.m["x.y"].aws_subnet.a["k"]`:    "module.m.aws_subnet.a",
		"module.a[1].module.b.aws_s3_bucket.c": "module.a.module.b.aws_s3_bucket.c",
	}
	for in, want := range tests {
		if got := ConfigAddress(in); got != want {
			t.Errorf("ConfigAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

const rawStateJSON = `{
  "version": 4,
  "terraform_version": "1.9.0",
  "serial": 12,
  "lineage": "3f1c",
  "outputs": {},
  "resources": [
    {"mode": "data", "type": "google_project", "name": "this",
     "provider": "provider[\"registry.terraform.io/hashicorp/google\"]",
     "instances": [{"attributes": {"number": "1"}}]},
    {"mode": "managed", "type": "google_sql_database_instance", "name": "main",
     "provider": "provider[\"registry.terraform.io/hashicorp/google\"]",
     "instances": [{"schema_version": 0,
       "attributes": {"name": "main", "root_password": "s3cret",
                      "settings": [{"availability_type": "ZONAL", "ip_configuration": [{"ipv4_enabled": true}]}]},
       "sensitive_attributes": [
         [{"type": "get_attr", "value": "root_password"}],
         [{"type": "get_attr", "value": "settings"}, {"type": "index", "value": {"value": 0, "type": "number"}},
          {"type": "get_attr", "value": "ip_configuration"}]
       ]}]},
    {"module": "module.gke[\"eu\"]", "mode": "managed", "type": "google_container_node_pool", "name": "pool",
     "provider": "module.gke.provider[\"registry.terraform.io/hashicorp/google-beta\"].west",
     "instances": [
       {"index_key": 0, "attributes": {"node_count": 1}},
       {"index_key": 1, "attributes": {"node_count": 3}}
     ]},
    {"mode": "managed", "type": "aws_s3_bucket", "name": "logs", "provider": "provider.aws",
     "instances": [{"index_key": "eu-west-1", "attributes": {"bucket": "logs"}}]}
  ]
}`

func TestLoadRawState(t *testing.T) {
	p := mustLoad(t, rawStateJSON)
	if p.Kind != "state" || p.TerraformVersion != "1.9.0" {
		t.Errorf("Kind = %q, version = %q", p.Kind, p.TerraformVersion)
	}
	var addrs []string
	for _, r := range p.Resources {
		addrs = append(addrs, r.Address+" "+r.Provider)
	}
	want := []string{
		`aws_s3_bucket.logs["eu-west-1"] aws`,
		"google_sql_database_instance.main google",
		`module.gke["eu"].google_container_node_pool.pool[0] google`,
		`module.gke["eu"].google_container_node_pool.pool[1] google`,
	}
	if diff := cmp.Diff(want, addrs); diff != "" {
		t.Errorf("resources (data sources left out), -want +got:\n%s", diff)
	}

	db := byAddr(t, p, "google_sql_database_instance.main")
	if db.Unknown != nil || db.Configured != nil {
		t.Error("a state has no unknown values and no configuration")
	}
	wantSensitive := map[string]any{
		"root_password": true,
		"settings":      []any{map[string]any{"ip_configuration": true}},
	}
	if diff := cmp.Diff(wantSensitive, db.Sensitive); diff != "" {
		t.Errorf("sensitive paths, -want +got:\n%s", diff)
	}
	pool := byAddr(t, p, `module.gke["eu"].google_container_node_pool.pool[1]`)
	if pool.Module != `module.gke["eu"]` || pool.Values["node_count"] != float64(3) {
		t.Errorf("pool = %+v", pool)
	}
}

func TestLoadRawStateEdgeCases(t *testing.T) {
	empty := mustLoad(t, `{"version": 4, "terraform_version": "1.9.0", "serial": 1, "lineage": "x", "resources": []}`)
	if len(empty.Resources) != 0 {
		t.Error("an empty state has no resources")
	}
	// .terraform/terraform.tfstate is a backend pointer, not a state.
	_, err := Load([]byte(`{"version": 3, "serial": 1, "lineage": "x", "backend": {"type": "gcs"}}`))
	if !errors.Is(err, ErrNotPlan) || !strings.Contains(err.Error(), "version 3") {
		t.Errorf("old state version: error = %v", err)
	}
	// An unreadable sensitive path hides the whole attribute.
	p := mustLoad(t, `{"version": 4, "serial": 1, "resources": [{"mode": "managed", "type": "aws_db_instance", "name": "a",
	  "provider": "provider[\"registry.terraform.io/hashicorp/aws\"]",
	  "instances": [{"attributes": {"x": [{"y": "z"}]}, "sensitive_attributes": [[{"type": "get_attr", "value": "x"}, {"type": "strange", "value": true}]]}]}]}`)
	if p.Resources[0].Sensitive["x"] != true {
		t.Errorf("Sensitive = %v", p.Resources[0].Sensitive)
	}
}
