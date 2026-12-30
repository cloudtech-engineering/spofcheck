package plan

import (
	"strings"
	"testing"
)

// What an unread module or an undecided count does and does not put in
// doubt, for a check of one bucket.
func TestWatch(t *testing.T) {
	bucket := Resource{Address: "aws_s3_bucket.logs", Type: "aws_s3_bucket"}
	other := Resource{Address: "aws_s3_bucket.states[0]", Type: "aws_s3_bucket", CountUnknown: true}
	versioning := func(ref string) Resource {
		return Resource{
			Address: "aws_s3_bucket_versioning.v[0]", Type: "aws_s3_bucket_versioning", CountUnknown: true,
			Refs: map[string][]string{"bucket": {ref}},
		}
	}
	const m = "module.tagging"

	cases := []struct {
		name   string
		extra  []Resource
		opaque []string
		fed    map[string]bool
		lookup func(ix Index)
		want   string // part of the reason, "" for none
	}{
		{
			name: "an unread module that is handed nothing cannot attach to the bucket", opaque: []string{m},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket_versioning") },
		},
		{
			name: "an unread module that is handed a resource may", opaque: []string{m}, fed: map[string]bool{m: true},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket_versioning") }, want: m + " could not be read",
		},
		{
			name: "any unread module may hold more buckets", opaque: []string{m},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket") }, want: m + " could not be read",
		},
		{
			name: "listing everything is in doubt with any unread module", opaque: []string{m},
			lookup: func(ix Index) { ix.All() }, want: m + " could not be read",
		},
		{
			name: "the second unread module is the one that is fed", opaque: []string{m, "module.asg"}, fed: map[string]bool{"module.asg": true},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket_versioning") }, want: "module.asg could not be read",
		},
		{
			name: "versioning of another bucket, count undecided", extra: []Resource{other, versioning("aws_s3_bucket.states")},
			lookup: func(ix Index) {
				for _, v := range ix.ByType("aws_s3_bucket_versioning") {
					ix.Related(v, "bucket", "aws_s3_bucket")
				}
			},
		},
		{
			name: "versioning of this bucket, count undecided", extra: []Resource{versioning("aws_s3_bucket.logs")},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket_versioning") }, want: "how many instances of aws_s3_bucket_versioning.v",
		},
		{
			name: "versioning of a bucket the code does not name, count undecided", extra: []Resource{versioning(UnresolvedPrefix + "var.bucket")},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket_versioning") }, want: "how many instances of aws_s3_bucket_versioning.v",
		},
		{
			name: "peers with an undecided count", extra: []Resource{other},
			lookup: func(ix Index) { ix.ByType("aws_s3_bucket") }, want: "how many instances of aws_s3_bucket.states",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ix, why := NewIndex(append([]Resource{bucket}, c.extra...)).Watch(bucket, c.opaque, c.fed)
			c.lookup(ix)
			got := why()
			if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
				t.Errorf("reason = %q, want %q", got, c.want)
			}
		})
	}
}
