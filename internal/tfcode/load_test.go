package tfcode

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
)

// write creates the files of a Terraform project in a temporary directory.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, files map[string]string) *plan.Plan {
	t.Helper()
	p, err := Load(write(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func find(t *testing.T, p *plan.Plan, addr string) plan.Resource {
	t.Helper()
	var all []string
	for _, r := range p.Resources {
		if r.Address == addr {
			return r
		}
		all = append(all, r.Address)
	}
	t.Fatalf("no resource %s; have %v", addr, all)
	return plan.Resource{}
}

func addresses(p *plan.Plan) []string {
	out := []string{}
	for _, r := range p.Resources {
		out = append(out, r.Address)
	}
	return out
}

func TestValues(t *testing.T) {
	p := load(t, map[string]string{"main.tf": `
variable "tier"   { default = "db-f1-micro" }
variable "ha"     {}
variable "secret" {
  default   = "hunter2"
  sensitive = true
}
locals {
  name   = "orders"
  labels = { team = "shop", env = upper("prod") }
}
resource "google_sql_database_instance" "main" {
  name                = "${local.name}-db"
  deletion_protection = null
  root_password       = var.secret
  labels              = local.labels
  settings {
    tier              = var.tier
    availability_type = var.ha ? "REGIONAL" : "ZONAL"
    disk_size         = 10 * 2
    backup_configuration {
      enabled = true
    }
    dynamic "database_flags" {
      for_each = var.flags
      content {
        name = database_flags.key
      }
    }
  }
  lifecycle {
    prevent_destroy = true
  }
  depends_on = [google_compute_network.main]
}
resource "google_compute_network" "main" {
  name = file("name.txt")
}
`})
	if p.Kind != plan.KindCode {
		t.Errorf("kind = %q", p.Kind)
	}
	r := find(t, p, "google_sql_database_instance.main")
	wantValues := map[string]any{
		"name":   "orders-db",
		"labels": map[string]any{"team": "shop", "env": "PROD"},
		"settings": []any{map[string]any{
			"tier":                 "db-f1-micro",
			"disk_size":            float64(20),
			"backup_configuration": []any{map[string]any{"enabled": true}},
		}},
	}
	if d := cmp.Diff(wantValues, r.Values); d != "" {
		t.Errorf("values (-want +got):\n%s", d)
	}
	wantUnknown := map[string]any{
		"root_password": true,
		"settings":      []any{map[string]any{"availability_type": true, "database_flags": true}},
	}
	if d := cmp.Diff(wantUnknown, r.Unknown); d != "" {
		t.Errorf("unknown (-want +got):\n%s", d)
	}
	wantRefs := map[string][]string{"settings.availability_type": {"?var.ha"}, "root_password": {"?var.secret"}}
	if d := cmp.Diff(wantRefs, r.Refs); d != "" {
		t.Errorf("refs (-want +got):\n%s", d)
	}
	wantConfigured := map[string]bool{"name": true, "deletion_protection": true, "root_password": true, "labels": true, "settings": true}
	if d := cmp.Diff(wantConfigured, r.Configured); d != "" {
		t.Errorf("configured (-want +got):\n%s", d)
	}
	if r.Provider != "google" || r.Type != "google_sql_database_instance" || r.Name != "main" || r.Module != "" {
		t.Errorf("identity: %+v", r)
	}
	// A function that reads the disk is not evaluated.
	if n := find(t, p, "google_compute_network.main"); n.Unknown["name"] != true {
		t.Errorf("file() must leave the value unknown: %+v", n)
	}
}

func TestCountAndForEach(t *testing.T) {
	p := load(t, map[string]string{"main.tf": `
variable "zones" { default = ["a", "b"] }
variable "n"     {}
resource "aws_subnet" "private" {
  count             = length(var.zones)
  availability_zone = "eu-west-1${var.zones[count.index]}"
  vpc_id            = aws_vpc.main.id
}
resource "aws_vpc" "main" {}
resource "aws_route_table_association" "private" {
  count     = 2
  subnet_id = aws_subnet.private[count.index].id
}
resource "aws_nat_gateway" "one" {
  subnet_id = aws_subnet.private[0].id
}
resource "aws_s3_bucket" "b" {
  for_each = { logs = "shop-logs", data = "shop-data" }
  bucket   = each.value
  tags     = { key = each.key }
}
resource "aws_instance" "none" {
  count = 0
}
resource "aws_instance" "some" {
  count = var.n
  tags  = { index = count.index }
}
resource "aws_instance" "each" {
  for_each = toset(var.names)
}
`})
	want := []string{
		"aws_instance.each", "aws_instance.some", "aws_nat_gateway.one",
		"aws_route_table_association.private[0]", "aws_route_table_association.private[1]",
		`aws_s3_bucket.b["data"]`, `aws_s3_bucket.b["logs"]`,
		"aws_subnet.private[0]", "aws_subnet.private[1]", "aws_vpc.main",
	}
	if d := cmp.Diff(want, addresses(p)); d != "" {
		t.Fatalf("addresses (-want +got):\n%s", d)
	}
	if z := find(t, p, "aws_subnet.private[1]").Values["availability_zone"]; z != "eu-west-1b" {
		t.Errorf("count.index: zone = %v", z)
	}
	if b := find(t, p, `aws_s3_bucket.b["logs"]`); b.Values["bucket"] != "shop-logs" || b.CountUnknown {
		t.Errorf("for_each: %+v", b)
	}
	for _, addr := range []string{"aws_instance.some", "aws_instance.each"} {
		if !find(t, p, addr).CountUnknown {
			t.Errorf("%s: the number of instances is not decided, and CountUnknown is not set", addr)
		}
	}
	if u := find(t, p, "aws_instance.some").Unknown["tags"]; u == nil {
		t.Error("count.index must be unknown when count is")
	}
	// A reference keeps a literal index, and one decided by count.index.
	if d := cmp.Diff([]string{"aws_subnet.private[0]"}, find(t, p, "aws_nat_gateway.one").Refs["subnet_id"]); d != "" {
		t.Errorf("literal index (-want +got):\n%s", d)
	}
	if d := cmp.Diff([]string{"aws_subnet.private[1]"}, find(t, p, "aws_route_table_association.private[1]").Refs["subnet_id"]); d != "" {
		t.Errorf("count.index (-want +got):\n%s", d)
	}
	ix := plan.NewIndex(p.Resources)
	if found, ok := ix.Related(find(t, p, "aws_nat_gateway.one"), "subnet_id", "aws_subnet"); !ok || len(found) != 1 || found[0].Address != "aws_subnet.private[0]" {
		t.Errorf("Related: %v %v", found, ok)
	}
}

func TestModules(t *testing.T) {
	dir := write(t, map[string]string{
		"live/main.tf": `
locals { ids = aws_subnet.a[*].id }
resource "aws_subnet" "a" { count = 2 }
module "db" {
  source   = "../modules/db"
  multi_az = true
  subnets  = local.ids
}
module "pair" {
  source = "../modules/db"
  count  = 2
}
module "maybe" {
  source = "../modules/db"
  count  = var.enabled ? 1 : 0
}
variable "enabled" {}
module "vpc" {
  source = "terraform-aws-modules/vpc/aws"
}
module "gone" {
  source = "git::https://example.com/modules.git//x"
}
`,
		"modules/db/main.tf": `
variable "multi_az" { default = false }
variable "subnets"  { default = [] }
variable "password" { sensitive = true }
resource "aws_db_instance" "this" {
  multi_az = var.multi_az
  password = var.password
}
resource "aws_db_subnet_group" "this" {
  subnet_ids = var.subnets
}
module "inner" {
  source = "./inner"
}
`,
		"modules/db/inner/main.tf":                    `resource "aws_kms_key" "k" {}`,
		"live/.terraform/modules/modules.json":        `{"Modules":[{"Key":"","Source":"","Dir":"."},{"Key":"vpc","Source":"registry.terraform.io/terraform-aws-modules/vpc/aws","Dir":".terraform/modules/vpc"}]}`,
		"live/.terraform/modules/vpc/main.tf":         `resource "aws_vpc" "this" {}`,
		"live/.terraform/modules/vpc/examples/x/x.tf": `resource "aws_vpc" "example" {}`,
	})
	p, err := Load(filepath.Join(dir, "live"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"aws_subnet.a[0]", "aws_subnet.a[1]",
		"module.db.aws_db_instance.this", "module.db.aws_db_subnet_group.this", "module.db.module.inner.aws_kms_key.k",
		"module.maybe.aws_db_instance.this", "module.maybe.aws_db_subnet_group.this", "module.maybe.module.inner.aws_kms_key.k",
		"module.pair[0].aws_db_instance.this", "module.pair[0].aws_db_subnet_group.this", "module.pair[0].module.inner.aws_kms_key.k",
		"module.pair[1].aws_db_instance.this", "module.pair[1].aws_db_subnet_group.this", "module.pair[1].module.inner.aws_kms_key.k",
		"module.vpc.aws_vpc.this",
	}
	if d := cmp.Diff(want, addresses(p)); d != "" {
		t.Fatalf("addresses (-want +got):\n%s", d)
	}
	if d := cmp.Diff([]string{"module.gone"}, p.Opaque); d != "" {
		t.Errorf("opaque (-want +got):\n%s", d)
	}
	db := find(t, p, "module.db.aws_db_instance.this")
	if db.Values["multi_az"] != true || db.Module != "module.db" {
		t.Errorf("argument of the module call: %+v", db)
	}
	if db.Unknown["password"] != true {
		t.Error("a sensitive variable must not be evaluated")
	}
	if find(t, p, "module.pair[1].aws_db_instance.this").Values["multi_az"] != false {
		t.Error("default of a module variable")
	}
	for _, addr := range []string{"module.maybe.aws_db_instance.this", "module.maybe.module.inner.aws_kms_key.k"} {
		if !find(t, p, addr).CountUnknown {
			t.Errorf("%s: the module's count is not decided, and CountUnknown is not set", addr)
		}
	}
	// A value handed to a module keeps the trail to the resources behind
	// it, through the caller's local and the module's variable.
	group := find(t, p, "module.db.aws_db_subnet_group.this")
	if d := cmp.Diff([]string{"aws_subnet.a"}, group.Refs["subnet_ids"]); d != "" {
		t.Errorf("refs through a module variable (-want +got):\n%s", d)
	}
	if found, ok := plan.NewIndex(p.Resources).Related(group, "subnet_ids", "aws_subnet"); !ok || len(found) != 2 {
		t.Errorf("Related through a module variable: %v %v", found, ok)
	}
}

func TestVariableValues(t *testing.T) {
	p := load(t, map[string]string{
		"main.tf": `
variable "a" { default = "default" }
variable "b" { default = "default" }
variable "c" { default = "default" }
variable "d" {}
resource "aws_ssm_parameter" "p" {
  name  = "${var.a}-${var.b}-${var.c}"
  value = var.d
}`,
		"terraform.tfvars":   "a = \"tfvars\"\nb = \"tfvars\"\n",
		"zz.auto.tfvars":     `b = "auto"`,
		"other.tfvars":       `c = "not loaded"`,
		"prod.tfvars.backup": `c = "not loaded"`,
	})
	r := find(t, p, "aws_ssm_parameter.p")
	if r.Values["name"] != "tfvars-auto-default" {
		t.Errorf("name = %v", r.Values["name"])
	}
	if r.Unknown["value"] != true || r.Refs["value"][0] != "?var.d" {
		t.Errorf("a variable without a value: %+v %+v", r.Unknown, r.Refs)
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load(write(t, map[string]string{"README.md": "x"})); !errors.Is(err, ErrNoCode) {
		t.Errorf("a directory without code: %v", err)
	}
	_, err := Load(write(t, map[string]string{"main.tf": `resource "aws_vpc" "main" {`}))
	if err == nil || !strings.Contains(err.Error(), "main.tf") {
		t.Errorf("a file that does not parse: %v", err)
	}
	// A local that refers to itself does not hang.
	p := load(t, map[string]string{"main.tf": "locals {\n  a = local.b\n  b = local.a\n}\nresource \"aws_vpc\" \"main\" {\n  cidr_block = local.a\n}\n"})
	if find(t, p, "aws_vpc.main").Unknown["cidr_block"] != true {
		t.Error("a circular local must be unknown")
	}
}

func TestInspect(t *testing.T) {
	dir := write(t, map[string]string{
		"live/main.tf":    "provider \"aws\" {}\nmodule \"db\" {\n  source = \"../modules/db\"\n}\nmodule \"vpc\" {\n  source = \"terraform-aws-modules/vpc/aws\"\n}\n",
		"backend/main.tf": "terraform {\n  backend \"s3\" {}\n}\n",
		"modules/db/x.tf": "terraform {\n  required_providers {\n    aws = { source = \"hashicorp/aws\" }\n  }\n}\n",
	})
	live, err := Inspect(filepath.Join(dir, "live"))
	if err != nil || !live.Configured || len(live.Calls) != 1 || live.Calls[0] != filepath.Join(dir, "modules", "db") {
		t.Errorf("live: %+v %v", live, err)
	}
	if b, _ := Inspect(filepath.Join(dir, "backend")); !b.Configured {
		t.Error("a backend block marks a root module")
	}
	if m, _ := Inspect(filepath.Join(dir, "modules", "db")); m.Configured {
		t.Error("required_providers does not mark a root module")
	}
}

// An index decided by each or count names the one instance referred to, not
// every instance of the block.
func TestIndexedReferences(t *testing.T) {
	p := load(t, map[string]string{"main.tf": `
variable "zones" { default = ["a", "b", "c"] }
variable "pick"  {}
resource "aws_subnet" "public" {
  for_each = toset(var.zones)
}
resource "aws_nat_gateway" "this" {
  for_each  = toset(["a"])
  subnet_id = aws_subnet.public[each.key].id
}
resource "aws_route" "first" {
  count          = 2
  nat_gateway_id = aws_nat_gateway.this[var.zones[0]].id
}
resource "aws_route" "undecided" {
  nat_gateway_id = aws_nat_gateway.this[var.pick].id
}
resource "aws_route" "mixed" {
  nat_gateway_id = coalesce(aws_nat_gateway.this["a"].id, one(values(aws_nat_gateway.this)).id)
}
`})
	for addr, want := range map[string][]string{
		`aws_nat_gateway.this["a"]`: {`aws_subnet.public["a"]`},
		`aws_route.first[1]`:        {`aws_nat_gateway.this["a"]`},
		// The key is not decided, or the block is also used whole: the
		// reference to the block stays.
		`aws_route.undecided`: {`?var.pick`, `aws_nat_gateway.this`},
		`aws_route.mixed`:     {`aws_nat_gateway.this`, `aws_nat_gateway.this["a"]`},
	} {
		attr := "subnet_id"
		if strings.HasPrefix(addr, "aws_route") {
			attr = "nat_gateway_id"
		}
		if d := cmp.Diff(want, find(t, p, addr).Refs[attr]); d != "" {
			t.Errorf("%s refs (-want +got):\n%s", addr, d)
		}
	}
}

// for_each over another resource gives one instance per instance of that
// resource, and each.value refers to it.
func TestForEachOverResource(t *testing.T) {
	p := load(t, map[string]string{"main.tf": `
variable "subnets" { default = { a = "10.0.0.0/24", b = "10.0.1.0/24" } }
variable "n"       {}
resource "aws_subnet" "private" {
  for_each   = var.subnets
  cidr_block = each.value
}
resource "aws_route_table" "private" {
  for_each = var.subnets
}
resource "aws_route_table_association" "private" {
  for_each       = aws_subnet.private
  subnet_id      = each.value.id
  route_table_id = aws_route_table.private[each.key].id
}
resource "aws_instance" "many" {
  count = var.n
}
resource "aws_eip" "undecided" {
  for_each = aws_instance.many
}
`})
	a := find(t, p, `aws_route_table_association.private["b"]`)
	if a.CountUnknown {
		t.Error("the number of associations is decided by the code")
	}
	if d := cmp.Diff([]string{`aws_subnet.private["b"]`}, a.Refs["subnet_id"]); d != "" {
		t.Errorf("subnet_id (-want +got):\n%s", d)
	}
	if d := cmp.Diff([]string{`aws_route_table.private["b"]`}, a.Refs["route_table_id"]); d != "" {
		t.Errorf("route_table_id (-want +got):\n%s", d)
	}
	// The resource iterated over has no for_each the files decide.
	if !find(t, p, "aws_eip.undecided").CountUnknown {
		t.Error("aws_eip.undecided should be flagged as undecided")
	}
}

// An unread module is marked as fed when its call hands it a resource or
// the output of another module, also through a local or a variable.
func TestOpaqueFed(t *testing.T) {
	dir := write(t, map[string]string{
		"main.tf": `
variable "env" { default = "prod" }
locals { logs = aws_s3_bucket.logs.id }
resource "aws_s3_bucket" "logs" {}
data "aws_region" "current" {}

module "tagging" {
  source = "git@example.com:org/tagging.git?ref=master"
  path   = path.module
  env    = var.env
  region = data.aws_region.current.name
}
module "direct" {
  source = "git@example.com:org/a.git"
  bucket = aws_s3_bucket.logs.id
}
module "by_local" {
  source = "git@example.com:org/b.git"
  bucket = local.logs
}
module "by_output" {
  source = "git@example.com:org/c.git"
  tags   = module.tagging.tags
}
module "only_depends" {
  source     = "git@example.com:org/d.git"
  depends_on = [aws_s3_bucket.logs]
}
module "inner" {
  source = "./inner"
  bucket = aws_s3_bucket.logs.id
}
`,
		"inner/main.tf": `
variable "bucket" {}
module "by_variable" {
  source = "git@example.com:org/e.git"
  bucket = var.bucket
}
`,
	})
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"module.direct": true, "module.by_local": true, "module.by_output": true,
		"module.inner.module.by_variable": true,
	}
	if d := cmp.Diff(want, p.OpaqueFed); d != "" {
		t.Errorf("fed (-want +got):\n%s", d)
	}
	if len(p.Opaque) != 6 {
		t.Errorf("opaque = %v", p.Opaque)
	}
}
