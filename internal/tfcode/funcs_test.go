package tfcode

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// The functions that Terraform defines differently from the cty library.
func TestTerraformFunctions(t *testing.T) {
	for expr, want := range map[string]cty.Value{
		`length("europe-west4-a")`:          cty.NumberIntVal(14),
		`length(["a", "b"])`:                cty.NumberIntVal(2),
		`length({ a = 1 })`:                 cty.NumberIntVal(1),
		`index(["a", "b", "c"], "c")`:       cty.NumberIntVal(2),
		`coalesce("", "b")`:                 cty.StringVal("b"),
		`coalesce(null, "a", "b")`:          cty.StringVal("a"),
		`lookup({ a = "x" }, "a")`:          cty.StringVal("x"),
		`lookup({ a = "x" }, "b", "other")`: cty.StringVal("other"),
	} {
		e, diags := hclsyntax.ParseExpression([]byte(expr), "test.tf", hcl.InitialPos)
		if diags.HasErrors() {
			t.Fatal(diags)
		}
		got, diags := e.Value(&hcl.EvalContext{Functions: functions})
		if diags.HasErrors() {
			t.Errorf("%s: %s", expr, diags)
			continue
		}
		if !got.RawEquals(want) {
			t.Errorf("%s = %#v, want %#v", expr, got, want)
		}
	}
	// Left undecided, not guessed.
	for _, expr := range []string{
		`length("zürich")`,
		`index(["a"], "z")`,
		`index([1, 2], "2")`,
		`coalesce("", 2)`,
		`lookup({ a = "x" }, "b")`,
	} {
		e, _ := hclsyntax.ParseExpression([]byte(expr), "test.tf", hcl.InitialPos)
		if got, diags := e.Value(&hcl.EvalContext{Functions: functions}); !diags.HasErrors() {
			t.Errorf("%s = %#v, want it undecided", expr, got)
		}
	}
}
