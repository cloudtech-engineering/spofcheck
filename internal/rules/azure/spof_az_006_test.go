package azure

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func TestAZ006(t *testing.T) {
	blob := func(props m) m { return m{"blob_properties": []any{props}} }

	runCases(t, checkAZ006, none, []ruleCase{
		{"fail: versioning false, no retention policy", plan.Resource{Values: blob(m{"versioning_enabled": false, "delete_retention_policy": []any{}})}, rules.Fail, nil},
		{"fail: block set, attributes absent (defaults are off)", plan.Resource{Values: blob(m{})}, rules.Fail, nil},
		{"fail: no blob_properties at all and nothing unknown (defaults are off)", plan.Resource{Values: m{"account_kind": "StorageV2"}}, rules.Fail, nil},
		{"fail: BlobStorage kind is checked too", plan.Resource{Values: m{"account_kind": "BlobStorage", "blob_properties": []any{m{"versioning_enabled": false}}}}, rules.Fail, nil},
		{"pass: versioning", plan.Resource{Values: blob(m{"versioning_enabled": true, "delete_retention_policy": []any{}})}, rules.Pass, nil},
		{"pass: retention policy", plan.Resource{Values: blob(m{"versioning_enabled": false, "delete_retention_policy": []any{m{"days": 7.0}}})}, rules.Pass, nil},
		{"pass: versioning known, retention policy unknown", plan.Resource{
			Values:  blob(m{"versioning_enabled": true}),
			Unknown: m{"blob_properties": []any{m{"delete_retention_policy": true}}},
		}, rules.Pass, nil},
		{"skip: blob_properties omitted, computed by the provider", plan.Resource{Values: m{}, Unknown: m{"blob_properties": true}}, rules.Skip, []string{"blob_properties"}},
		{"skip: versioning unknown", plan.Resource{
			Values:  blob(m{"delete_retention_policy": []any{}}),
			Unknown: m{"blob_properties": []any{m{"versioning_enabled": true}}},
		}, rules.Skip, []string{"blob_properties.versioning_enabled"}},
		{"skip: FileStorage", plan.Resource{Values: m{"account_kind": "FileStorage"}}, rules.Skip, []string{"FileStorage"}},
		{"skip: account_kind unknown", plan.Resource{Values: m{}, Unknown: m{"account_kind": true}}, rules.Skip, []string{"account_kind"}},
	})
}
