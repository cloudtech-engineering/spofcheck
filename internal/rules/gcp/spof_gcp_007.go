package gcp

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-GCP-007",
			Title:       "Storage bucket has neither versioning nor soft delete",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "google",
			Resources:   []string{bucket},
			Rationale:   "With object versioning off and soft delete disabled, an object that is deleted or overwritten is gone at once. There is no earlier copy to restore.",
			Remediation: "Add a versioning block with enabled = true, or remove retention_duration_seconds = 0 from soft_delete_policy",
			References: []string{
				docsBase + "storage_bucket#versioning-1",
				docsBase + "storage_bucket#soft_delete_policy-1",
				"https://cloud.google.com/storage/docs/soft-delete",
			},
		},
		Fn: checkGCP007,
	})
}

func checkGCP007(r rules.Resource, _ rules.Index) rules.Result {
	const (
		versioningAttr = "versioning.enabled"
		softDeleteAttr = "soft_delete_policy.retention_duration_seconds"
	)

	// Versioning on is enough, whatever soft delete says.
	versioned, versioningKnown, versioningPresent := rules.GetBool(r, versioningAttr)
	if _, blockKnown := rules.HasBlock(r, "versioning"); !blockKnown {
		versioningKnown = false
	}
	if versioningKnown && versioningPresent && versioned {
		return rules.Passed()
	}

	if _, blockKnown := rules.HasBlock(r, "soft_delete_policy"); !blockKnown {
		return rules.SkippedUnknown("soft_delete_policy")
	}
	seconds, known, present := rules.GetInt(r, softDeleteAttr)
	if !known {
		return rules.SkippedUnknown(softDeleteAttr)
	}
	// Absent: soft delete stays on. Without the block the server-side value
	// is kept, and inside the block the default is 604800 seconds (7 days).
	// Only an explicit 0 disables it.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/storage_bucket#retention_duration_seconds-1
	if !present || seconds != 0 {
		return rules.Passed()
	}

	if !versioningKnown {
		return rules.SkippedUnknown("versioning")
	}
	// Absent: without a versioning block with enabled = true, versioning is
	// off.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/storage_bucket#versioning-1
	return rules.Failed("Bucket has soft delete disabled (retention_duration_seconds = 0) and object versioning off. A deleted or overwritten object cannot be restored.")
}
