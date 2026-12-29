package aws

import "github.com/cloudtech-engineering/spofcheck/internal/rules"

func init() {
	rules.Register(rules.Func{
		M: rules.Meta{
			ID:          "SPOF-AWS-009",
			Title:       "S3 bucket has no versioning",
			Category:    rules.DataProtection,
			Severity:    rules.Medium,
			Provider:    "aws",
			Resources:   []string{"aws_s3_bucket"},
			Rationale:   "Without versioning, an object that is deleted or overwritten is gone at once. There is no earlier copy to restore, whether the cause is a bad script, a bad deploy or a mistake in the console.",
			Remediation: "Add an aws_s3_bucket_versioning resource for the bucket with status = \"Enabled\". If the contents can be recreated, record that under ignore in .spofcheck.yaml",
			References: []string{
				docs + "s3_bucket_versioning",
				docs + "s3_bucket#versioning-1",
				"https://docs.aws.amazon.com/AmazonS3/latest/userguide/Versioning.html",
			},
		},
		Fn: checkAWS009,
	})
}

func checkAWS009(r rules.Resource, all rules.Index) rules.Result {
	const statusAttr = "versioning_configuration.status"

	// An aws_s3_bucket_versioning resource for this bucket decides.
	name, nameKnown, namePresent := rules.GetString(r, "bucket")
	uncertain := ""
	for _, v := range all.ByType("aws_s3_bucket_versioning") {
		buckets, state := follow(all, v, "bucket", "aws_s3_bucket")
		mine := false
		switch state {
		case linkUnresolved:
			if uncertain == "" {
				uncertain = v.Address
			}
		case linkResolved:
			mine = containsAddr(buckets, r.Address)
		case linkExternal:
			// A literal bucket name; the bucket's ID is not known before it
			// is created, its name is.
			target, _, _ := rules.GetString(v, "bucket")
			mine = nameKnown && namePresent && name != "" && target == name
		}
		if !mine {
			continue
		}
		status, known, present := rules.GetString(v, statusAttr)
		if !known || !present {
			return rules.SkippedUnknown(statusAttr + " of " + v.Address)
		}
		if status == "Enabled" {
			return rules.Passed()
		}
		// Suspended keeps the versions that exist and makes no new ones;
		// Disabled is a bucket that was never versioned.
		// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_bucket_versioning#status-1
		return rules.Failed("Bucket versioning is %s (%s). A deleted or overwritten object cannot be restored.", status, v.Address)
	}

	// Object Lock turns versioning on and keeps it on.
	// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_bucket#object_lock_enabled-1
	if locked, known, present := rules.GetBool(r, "object_lock_enabled"); known && present && locked {
		return rules.Passed()
	}

	// The bucket's own versioning attribute: the deprecated inline block in a
	// plan, and the bucket's real setting in a state.
	_, blockKnown := rules.HasBlock(r, "versioning")
	enabled, known, present := rules.GetBool(r, "versioning.enabled")
	if blockKnown && known && present && enabled {
		return rules.Passed()
	}
	if uncertain != "" {
		return rules.Skipped("cannot tell which bucket %s applies to", uncertain)
	}
	if !blockKnown || !known {
		// Computed on a bucket that does not exist yet. With nothing written
		// and no aws_s3_bucket_versioning for it, a new bucket is
		// unversioned: that is the S3 default.
		// https://docs.aws.amazon.com/AmazonS3/latest/userguide/Versioning.html
		if !rules.OmittedInConfig(r, "versioning") {
			return rules.SkippedUnknown("versioning")
		}
	}
	return rules.Failed("Bucket has no versioning: it is not enabled on the bucket and no aws_s3_bucket_versioning in this Terraform project turns it on. A deleted or overwritten object cannot be restored.")
}
