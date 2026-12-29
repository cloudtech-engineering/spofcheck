package aws

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAWS009(t *testing.T) {
	const bucket = "aws_s3_bucket.assets"
	versioning := func(status any, r refs) plan.Resource {
		v := vals{"versioning_configuration": []any{vals{"status": status}}}
		if r == nil {
			v["bucket"] = "acme-assets"
		}
		return res("aws_s3_bucket_versioning.assets", v, r)
	}
	byRef := refs{"bucket": {bucket}}
	inState := func(enabled bool) plan.Resource {
		return res(bucket, vals{"id": "acme-assets", "bucket": "acme-assets", "versioning": []any{vals{"enabled": enabled, "mfa_delete": false}}}, nil)
	}
	planned := func() plan.Resource {
		r := unknown(res(bucket, vals{"bucket": "acme-assets"}, nil), "id", "versioning")
		r.Configured = map[string]bool{"bucket": true}
		return r
	}
	statusUnknown := versioning(nil, byRef)
	statusUnknown.Values = vals{"versioning_configuration": []any{vals{}}}
	statusUnknown.Unknown = vals{"versioning_configuration": []any{vals{"status": true}}}
	inlineWritten := planned()
	inlineWritten.Configured["versioning"] = true

	runCases(t, checkAWS009, []ruleCase{
		{name: "fail: state, versioning off", r: inState(false), want: rules.Fail, msg: "no versioning"},
		{name: "fail: new bucket, nothing written, default is unversioned", r: planned(), want: rules.Fail},
		{name: "fail: versioning resource suspended", r: planned(), rest: []plan.Resource{versioning("Suspended", byRef)}, want: rules.Fail, msg: "Suspended"},
		{name: "fail: versioning resource belongs to another bucket", r: planned(), rest: []plan.Resource{
			res("aws_s3_bucket.other", nil, nil), res("aws_s3_bucket_versioning.other", vals{"versioning_configuration": []any{vals{"status": "Enabled"}}}, refs{"bucket": {"aws_s3_bucket.other"}}),
		}, want: rules.Fail},
		{name: "pass: versioning resource by reference", r: planned(), rest: []plan.Resource{versioning("Enabled", byRef)}, want: rules.Pass},
		{name: "pass: versioning resource by literal name", r: planned(), rest: []plan.Resource{versioning("Enabled", nil)}, want: rules.Pass},
		{name: "pass: state, matched by id", r: inState(false), rest: []plan.Resource{versioning("Enabled", nil)}, want: rules.Pass},
		{name: "pass: state, versioning on, managed elsewhere", r: inState(true), want: rules.Pass},
		{name: "pass: object lock", r: res(bucket, vals{"object_lock_enabled": true}, nil), want: rules.Pass},
		{name: "skip: status unknown", r: planned(), rest: []plan.Resource{statusUnknown}, want: rules.Skip, msg: "versioning_configuration.status"},
		{name: "skip: versioning resource through a variable", r: planned(), rest: []plan.Resource{versioning("Enabled", refs{"bucket": {plan.UnresolvedPrefix + "var.bucket"}})}, want: rules.Skip, msg: "aws_s3_bucket_versioning.assets"},
		{name: "skip: inline block written, value unknown", r: inlineWritten, want: rules.Skip, msg: "versioning"},
	})
}
