package azure

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-006",
			Title:       "Storage account has neither blob versioning nor blob soft delete",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_storage_account"},
			Rationale:   "With neither blob versioning nor blob soft delete, a blob that is overwritten or deleted by mistake, by a script or by a faulty deployment is gone at once. There is no earlier version and no retention period to recover it from.",
			Remediation: "In blob_properties, set versioning_enabled = true or add a delete_retention_policy block",
			References: []string{
				registry + "storage_account",
				"https://learn.microsoft.com/azure/storage/blobs/data-protection-overview",
			},
		},
		Fn: checkAZ006,
	})
}

func checkAZ006(r rules.Resource, _ rules.Index) rules.Result {
	kind, known, present := rules.GetString(r, "account_kind")
	if !known {
		return rules.SkippedUnknown("account_kind")
	}
	// Absent: account_kind defaults to StorageV2, which stores blobs.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/storage_account#account_kind-1
	if present && kind == "FileStorage" {
		return rules.Skipped("account_kind is FileStorage, which holds no blobs")
	}

	// blob_properties is computed when it is omitted: the plan then marks it
	// as unknown, and the helpers report every path below it as unknown.
	versioning, vKnown, vPresent := rules.GetBool(r, "blob_properties.versioning_enabled")
	if vKnown && vPresent && versioning {
		return rules.Passed()
	}
	retention, rKnown := rules.HasBlock(r, "blob_properties.delete_retention_policy")
	if rKnown && retention {
		return rules.Passed()
	}
	if !vKnown {
		return rules.SkippedUnknown("blob_properties.versioning_enabled")
	}
	if !rKnown {
		return rules.SkippedUnknown("blob_properties.delete_retention_policy")
	}
	// Absent: versioning_enabled defaults to false, and without a
	// delete_retention_policy block blob soft delete is off.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/storage_account#versioning_enabled-1
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/storage_account#delete_retention_policy-1
	return rules.Failed("Storage account has no blob versioning and no blob delete_retention_policy. A blob that is overwritten or deleted cannot be recovered.")
}
