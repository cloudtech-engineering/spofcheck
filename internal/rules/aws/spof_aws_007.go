package aws

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-007",
			Title:       "DynamoDB table has no point-in-time recovery",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "aws",
			Resources:   []string{"aws_dynamodb_table"},
			Rationale:   "Without point-in-time recovery, a bad deploy or a script that overwrites or deletes items cannot be undone. The only way back is an on-demand backup, if someone took one.",
			Remediation: "Add a point_in_time_recovery block with enabled = true",
			References: []string{
				docs + "dynamodb_table#point_in_time_recovery-1",
				"https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/Point-in-time-recovery.html",
			},
		},
		Fn: checkAWS007,
	})
}

func checkAWS007(r rules.Resource, _ rules.Index) rules.Result {
	// A table whose only key is LockID is the lock table of Terraform's S3
	// backend. It holds a lock while a run is in progress and nothing worth
	// restoring.
	// https://developer.hashicorp.com/terraform/language/backend/s3#dynamodb-state-locking
	hash, hashKnown, _ := rules.GetString(r, "hash_key")
	_, rangeKnown, rangePresent := rules.GetString(r, "range_key")
	if hashKnown && hash == "LockID" && rangeKnown && !rangePresent {
		return rules.Passed()
	}
	has, known := rules.HasBlock(r, "point_in_time_recovery")
	if !known {
		return rules.SkippedUnknown("point_in_time_recovery")
	}
	// Absent block: "If the point_in_time_recovery block is not provided,
	// this defaults to false".
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/dynamodb_table#point_in_time_recovery-1
	if !has {
		return rules.Failed("DynamoDB table has no point-in-time recovery. Items overwritten or deleted by mistake cannot be restored.")
	}
	enabled, known, present := rules.GetBool(r, "point_in_time_recovery.enabled")
	if !known {
		return rules.SkippedUnknown("point_in_time_recovery.enabled")
	}
	// enabled is required inside the block, so absent only happens in
	// malformed input; treat it like false.
	if !present || !enabled {
		return rules.Failed("DynamoDB table has point-in-time recovery turned off. Items overwritten or deleted by mistake cannot be restored.")
	}
	return rules.Passed()
}
