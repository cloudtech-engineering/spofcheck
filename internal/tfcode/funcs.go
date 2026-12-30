package tfcode

import (
	"errors"

	"github.com/hashicorp/hcl/v2/ext/tryfunc"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

// functions are the Terraform functions that only compute on their
// arguments. A call to any other function (file, timestamp, cidrsubnet and so
// on) fails to evaluate, and the value is then treated as unknown.
var functions = map[string]function.Function{
	"abs": stdlib.AbsoluteFunc, "ceil": stdlib.CeilFunc, "floor": stdlib.FloorFunc,
	"max": stdlib.MaxFunc, "min": stdlib.MinFunc, "parseint": stdlib.ParseIntFunc,
	"pow": stdlib.PowFunc, "signum": stdlib.SignumFunc,

	"chomp": stdlib.ChompFunc, "format": stdlib.FormatFunc, "formatlist": stdlib.FormatListFunc,
	"indent": stdlib.IndentFunc, "join": stdlib.JoinFunc, "lower": stdlib.LowerFunc,
	"upper": stdlib.UpperFunc, "regex": stdlib.RegexFunc, "regexall": stdlib.RegexAllFunc,
	"split": stdlib.SplitFunc, "strrev": stdlib.ReverseFunc, "substr": stdlib.SubstrFunc,
	"title": stdlib.TitleFunc, "trim": stdlib.TrimFunc, "trimprefix": stdlib.TrimPrefixFunc,
	"trimsuffix": stdlib.TrimSuffixFunc, "trimspace": stdlib.TrimSpaceFunc,

	"chunklist": stdlib.ChunklistFunc, "coalesce": coalesceFunc, "coalescelist": stdlib.CoalesceListFunc,
	"compact": stdlib.CompactFunc, "concat": stdlib.ConcatFunc, "contains": stdlib.ContainsFunc,
	"distinct": stdlib.DistinctFunc, "element": stdlib.ElementFunc, "flatten": stdlib.FlattenFunc,
	"index": indexFunc, "keys": stdlib.KeysFunc, "length": lengthFunc,
	"lookup": lookupFunc, "merge": stdlib.MergeFunc, "range": stdlib.RangeFunc,
	"reverse": stdlib.ReverseListFunc, "setintersection": stdlib.SetIntersectionFunc,
	"setproduct": stdlib.SetProductFunc, "setsubtract": stdlib.SetSubtractFunc,
	"setunion": stdlib.SetUnionFunc, "slice": stdlib.SliceFunc, "sort": stdlib.SortFunc,
	"values": stdlib.ValuesFunc, "zipmap": stdlib.ZipmapFunc,

	"jsondecode": stdlib.JSONDecodeFunc, "jsonencode": stdlib.JSONEncodeFunc,

	"tostring": stdlib.MakeToFunc(cty.String), "tonumber": stdlib.MakeToFunc(cty.Number),
	"tobool": stdlib.MakeToFunc(cty.Bool), "tolist": stdlib.MakeToFunc(cty.List(cty.DynamicPseudoType)),
	"toset": stdlib.MakeToFunc(cty.Set(cty.DynamicPseudoType)), "tomap": stdlib.MakeToFunc(cty.Map(cty.DynamicPseudoType)),

	"try": tryfunc.TryFunc, "can": tryfunc.CanFunc,
}

// Four functions of Terraform differ from the ones of the same name in the
// cty library, so they are written here the way Terraform defines them.
// https://developer.hashicorp.com/terraform/language/functions

var errUndecided = errors.New("not decided by the files")

// lengthFunc: the length of a list, a map or a string. Terraform counts the
// characters of a string as a reader sees them; for plain ASCII that is the
// number of bytes, and any other string is left undecided.
var lengthFunc = function.New(&function.Spec{
	Params: []function.Parameter{{Name: "value", Type: cty.DynamicPseudoType}},
	Type:   function.StaticReturnType(cty.Number),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		v := args[0]
		if v.Type() == cty.String {
			str := v.AsString()
			for i := 0; i < len(str); i++ {
				if str[i] >= 0x80 {
					return cty.NilVal, errUndecided
				}
			}
			return cty.NumberIntVal(int64(len(str))), nil
		}
		if !v.CanIterateElements() || !v.IsWhollyKnown() {
			return cty.NilVal, errUndecided
		}
		return cty.NumberIntVal(int64(v.LengthInt())), nil
	},
})

// indexFunc: index(list, value) is the position of value in the list.
var indexFunc = function.New(&function.Spec{
	Params: []function.Parameter{
		{Name: "list", Type: cty.DynamicPseudoType},
		{Name: "value", Type: cty.DynamicPseudoType},
	},
	Type: function.StaticReturnType(cty.Number),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		list, want := args[0], args[1]
		if !(list.Type().IsListType() || list.Type().IsTupleType()) || !list.IsWhollyKnown() || !want.IsWhollyKnown() || want.IsNull() {
			return cty.NilVal, errUndecided
		}
		i := 0
		for it := list.ElementIterator(); it.Next(); i++ {
			_, v := it.Element()
			if v.IsNull() || !v.Type().Equals(want.Type()) {
				// Terraform converts between types here; this does not.
				return cty.NilVal, errUndecided
			}
			if v.RawEquals(want) {
				return cty.NumberIntVal(int64(i)), nil
			}
		}
		return cty.NilVal, errUndecided
	},
})

// coalesceFunc: the first argument that is neither null nor an empty string.
// Only strings are decided here: Terraform converts mixed types.
var coalesceFunc = function.New(&function.Spec{
	VarParam: &function.Parameter{Name: "vals", Type: cty.DynamicPseudoType, AllowNull: true, AllowUnknown: true, AllowDynamicType: true},
	Type:     function.StaticReturnType(cty.String),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		for _, v := range args {
			if !v.IsKnown() || (!v.IsNull() && v.Type() != cty.String) {
				return cty.NilVal, errUndecided
			}
			if v.IsNull() || v.AsString() == "" {
				continue
			}
			return v, nil
		}
		return cty.NilVal, errUndecided
	},
})

// lookupFunc: lookup(map, key, default). The default may be left out.
var lookupFunc = function.New(&function.Spec{
	Params: []function.Parameter{
		{Name: "map", Type: cty.DynamicPseudoType},
		{Name: "key", Type: cty.String},
	},
	VarParam: &function.Parameter{Name: "default", Type: cty.DynamicPseudoType, AllowNull: true},
	Type:     function.StaticReturnType(cty.DynamicPseudoType),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		m, key := args[0], args[1].AsString()
		if !(m.Type().IsMapType() || m.Type().IsObjectType()) || m.IsNull() || !m.IsKnown() || len(args) > 3 {
			return cty.NilVal, errUndecided
		}
		for it := m.ElementIterator(); it.Next(); {
			k, v := it.Element()
			if k.AsString() == key {
				return v, nil
			}
		}
		if len(args) == 3 {
			return args[2], nil
		}
		return cty.NilVal, errUndecided
	},
})
