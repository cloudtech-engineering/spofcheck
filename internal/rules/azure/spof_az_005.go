package azure

import (
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AZ-005",
			Title:       "Storage account is locally redundant",
			Category:    rules.Redundancy,
			Severity:    rules.Medium,
			Provider:    "azurerm",
			Resources:   []string{"azurerm_storage_account"},
			Rationale:   "Locally redundant storage (LRS) keeps all three copies of the data in one datacenter. If that datacenter is down the account is unavailable, and if it is destroyed the data is lost.",
			Remediation: "Set account_replication_type to ZRS, GRS, RAGRS, GZRS or RAGZRS",
			References: []string{
				registry + "storage_account",
				"https://learn.microsoft.com/azure/storage/common/storage-redundancy",
			},
		},
		Fn: checkAZ005,
	})
}

func checkAZ005(r rules.Resource, _ rules.Index) rules.Result {
	repl, known, present := rules.GetString(r, "account_replication_type")
	if !known {
		return rules.SkippedUnknown("account_replication_type")
	}
	// account_replication_type is required, so there is no default to apply.
	// https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/storage_account#account_replication_type-1
	if !present {
		return rules.Skipped("account_replication_type is not set")
	}
	if strings.EqualFold(repl, "LRS") {
		return rules.Failed("Storage account uses account_replication_type LRS. All copies of the data are in one datacenter.")
	}
	return rules.Passed()
}
