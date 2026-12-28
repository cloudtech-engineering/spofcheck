package rules

import (
	"testing"

	"github.com/cloudtech-engineering/spofcheck/internal/plan"
)

func res(values, unknown, sensitive map[string]any) Resource {
	return plan.Resource{Address: "x.y", Values: values, Unknown: unknown, Sensitive: sensitive}
}

func TestGetBool(t *testing.T) {
	tests := []struct {
		name                  string
		r                     Resource
		path                  string
		value, known, present bool
	}{
		{"known true", res(map[string]any{"multi_az": true}, nil, nil), "multi_az", true, true, true},
		{"known false", res(map[string]any{"multi_az": false}, nil, nil), "multi_az", false, true, true},
		{"absent", res(map[string]any{}, nil, nil), "multi_az", false, true, false},
		{"null", res(map[string]any{"multi_az": nil}, nil, nil), "multi_az", false, true, false},
		{"unknown", res(map[string]any{}, map[string]any{"multi_az": true}, nil), "multi_az", false, false, false},
		{"sensitive", res(map[string]any{"multi_az": true}, nil, map[string]any{"multi_az": true}), "multi_az", false, false, false},
		{"nested block", res(map[string]any{"settings": []any{map[string]any{"backup_configuration": []any{map[string]any{"enabled": true}}}}}, nil, nil),
			"settings.backup_configuration.enabled", true, true, true},
		{"nested block with index", res(map[string]any{"settings": []any{map[string]any{"backup_configuration": []any{map[string]any{"enabled": true}}}}}, nil, nil),
			"settings.0.backup_configuration.0.enabled", true, true, true},
		{"omitted block is absent", res(map[string]any{"settings": []any{map[string]any{"backup_configuration": []any{}}}}, nil, nil),
			"settings.backup_configuration.enabled", false, true, false},
		{"nested unknown", res(map[string]any{"settings": []any{map[string]any{}}}, map[string]any{"settings": []any{map[string]any{"backup_configuration": []any{map[string]any{"enabled": true}}}}}, nil),
			"settings.backup_configuration.enabled", false, false, false},
		{"parent unknown", res(map[string]any{}, map[string]any{"settings": true}, nil), "settings.backup_configuration.enabled", false, false, false},
		{"wrong type is absent", res(map[string]any{"multi_az": "yes"}, nil, nil), "multi_az", false, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, k, p := GetBool(tt.r, tt.path)
			if v != tt.value || k != tt.known || p != tt.present {
				t.Errorf("GetBool = (%v, %v, %v), want (%v, %v, %v)", v, k, p, tt.value, tt.known, tt.present)
			}
		})
	}
}

func TestGetIntStringList(t *testing.T) {
	r := res(map[string]any{
		"min_size": float64(1),
		"count":    "3",
		"sku":      "LRS",
		"zones":    []any{"1", "2"},
		"empty":    []any{},
		"partial":  []any{"a"},
	}, map[string]any{"partial": []any{false, true}, "later": true}, nil)

	if v, k, p := GetInt(r, "min_size"); v != 1 || !k || !p {
		t.Errorf("GetInt(min_size) = %v %v %v", v, k, p)
	}
	if v, k, p := GetInt(r, "count"); v != 3 || !k || !p {
		t.Errorf("GetInt(count) = %v %v %v", v, k, p)
	}
	if _, k, p := GetInt(r, "later"); k || p {
		t.Errorf("GetInt(later) should be unknown")
	}
	if v, k, p := GetString(r, "sku"); v != "LRS" || !k || !p {
		t.Errorf("GetString(sku) = %v %v %v", v, k, p)
	}
	if v, k, p := GetStrings(r, "zones"); len(v) != 2 || !k || !p {
		t.Errorf("GetStrings(zones) = %v %v %v", v, k, p)
	}
	if v, k, p := GetList(r, "empty"); len(v) != 0 || !k || !p {
		t.Errorf("GetList(empty) = %v %v %v", v, k, p)
	}
	if _, k, _ := GetList(r, "partial"); k {
		t.Errorf("GetList(partial) should be unknown: one element is only known after apply")
	}
	if _, k, p := GetList(r, "missing"); !k || p {
		t.Errorf("GetList(missing) should be known and absent")
	}
}

func TestHasBlock(t *testing.T) {
	r := res(map[string]any{
		"high_availability": []any{map[string]any{"mode": "ZoneRedundant"}},
		"omitted":           []any{},
	}, map[string]any{"computed": true, "high_availability": []any{map[string]any{"standby_availability_zone": true}}}, nil)

	if has, known := HasBlock(r, "high_availability"); !has || !known {
		t.Errorf("high_availability: has=%v known=%v", has, known)
	}
	if has, known := HasBlock(r, "omitted"); has || !known {
		t.Errorf("omitted: has=%v known=%v", has, known)
	}
	if has, known := HasBlock(r, "missing"); has || !known {
		t.Errorf("missing: has=%v known=%v", has, known)
	}
	if _, known := HasBlock(r, "computed"); known {
		t.Errorf("computed block should be unknown")
	}
}

func TestRegistryRejectsBrokenRules(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Register accepted a rule without a rationale")
		}
	}()
	Register(Func{M: Meta{ID: "SPOF-TEST-001", Title: "t", Category: Redundancy, Severity: High, Provider: "aws", Resources: []string{"x"}}})
}
