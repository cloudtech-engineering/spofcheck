package azure

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-007",
			Title:       "Key Vault has no purge protection",
			Category:    rules.ChangeSafety,
			Severity:    rules.Medium,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_key_vault"},
			Rationale:   "Without purge protection, a deleted vault or a deleted key, secret or certificate can be purged for good before the soft-delete retention period ends. Data encrypted with a purged key cannot be read again.",
			Remediation: "Set purge_protection_enabled = true (it cannot be turned off again once enabled)",
			References: []string{
				registry + "key_vault",
				"https://learn.microsoft.com/azure/key-vault/general/soft-delete-overview",
			},
		},
		Fn: checkAZ007,
	})
}

func checkAZ007(r rules.Resource, _ rules.Index) rules.Result {
	enabled, known, present := rules.GetBool(r, "purge_protection_enabled")
	if !known {
		return rules.SkippedUnknown("purge_protection_enabled")
	}
	// Absent: purge_protection_enabled is optional and the documentation
	// states no default; Key Vault leaves purge protection off unless it is
	// requested.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/key_vault#purge_protection_enabled-1
	if !present || !enabled {
		return rules.Failed("Key Vault has no purge protection. A deleted vault, key or secret can be purged permanently before the retention period ends.")
	}
	return rules.Passed()
}
