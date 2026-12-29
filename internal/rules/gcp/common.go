package gcp

import (
	"regexp"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/rules"
)

const (
	docsBase = "https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/"

	sqlInstance   = "google_sql_database_instance"
	gkeCluster    = "google_container_cluster"
	gkeNodePool   = "google_container_node_pool"
	zonalMIG      = "google_compute_instance_group_manager"
	regionalMIG   = "google_compute_region_instance_group_manager"
	regionScaler  = "google_compute_region_autoscaler"
	redisInstance = "google_redis_instance"
	bucket        = "google_storage_bucket"

	disk           = "google_compute_disk"
	diskAttachment = "google_compute_disk_resource_policy_attachment"
	instance       = "google_compute_instance"
)

// zoneRe matches a zone name such as europe-west1-b. A region (europe-west1)
// has no trailing letter.
var zoneRe = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]+-[a-z]$`)

func isZone(location string) bool { return zoneRe.MatchString(location) }

// sqlReadReplica reports whether a Cloud SQL instance is a read replica.
// A replica is not the primary copy of the data, so the rules about
// availability and backups of the primary do not apply to it. When skip is
// true the caller returns res.
func sqlReadReplica(r rules.Resource) (res rules.Result, skip bool) {
	master, known, present := rules.GetString(r, "master_instance_name")
	if !known {
		return rules.SkippedUnknown("master_instance_name"), true
	}
	if present && master != "" {
		return rules.Skipped("read replica of %s", master), true
	}
	return rules.Result{}, false
}

// sqlBackupsEnabled reads settings.backup_configuration.enabled.
func sqlBackupsEnabled(r rules.Resource) (enabled, known bool) {
	if _, blockKnown := rules.HasBlock(r, "settings.backup_configuration"); !blockKnown {
		return false, false
	}
	v, known, present := rules.GetBool(r, "settings.backup_configuration.enabled")
	if !known {
		return false, false
	}
	// Absent: automated backups are on only when enabled is set to true.
	// https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance#enabled-1
	return present && v, true
}

// lastSegment returns the part after the last slash: the name in a self link
// or URL, or the value itself.
func lastSegment(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}
