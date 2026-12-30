# MVP specification

This is the rule catalogue and the acceptance criteria for v0.1.0.

## Provider versions and documentation

Attribute names and defaults below were checked on 2026-12-28 against the documentation in each provider's `main` branch. Latest release tags on that date:

| Provider | Version checked | Docs |
|---|---|---|
| `hashicorp/aws` | v6.75.0 | https://registry.terraform.io/providers/hashicorp/aws/latest/docs |
| `hashicorp/azurerm` | v5.16.0 | https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs |
| `hashicorp/google` | v8.12.0 | https://registry.terraform.io/providers/hashicorp/google/latest/docs |

The check covered that each attribute exists and what its documented default is. It did not cover the exact shape of those attributes inside plan JSON (nested blocks appear as lists of objects), nor older provider major versions, where some names differ (for example `auto_scaling_enabled` on AKS node pools was `enable_auto_scaling` before azurerm v4). **Re-verify each rule when implementing it**, and correct this file where it is wrong.

The MVP targets the current major version of each provider only.

## Rule catalogue

24 rules in the original catalogue, eight per cloud, plus the rules under "Added after the first real scans". Rules in the same row of the equivalence table at the end cover the same risk on each cloud.

Legend: **Cat** R = Redundancy, D = Data protection, S = Change safety, C = Capacity. **X** marks a cross-resource rule.

### AWS (`aws`)

| ID | Sev | Cat | Resource | Fails when | X |
|---|---|---|---|---|---|
| SPOF-AWS-001 | High | R | `aws_db_instance` | `multi_az` is false or absent. Skip for read replicas (`replicate_source_db` or `replicate_source_db_cluster` set). | |
| SPOF-AWS-002 | High | D | `aws_db_instance`, `aws_rds_cluster` | `backup_retention_period` is 0. The default differs: `0` for `aws_db_instance` (absent means fail), `1` for `aws_rds_cluster` (absent means pass). Skip `aws_db_instance` read replicas, as in 001. | |
| SPOF-AWS-003 | Medium | S | `aws_db_instance`, `aws_rds_cluster` | `deletion_protection` is false or absent (default `false`), or `skip_final_snapshot` is true (default `false`). Report as one finding listing whichever apply. | |
| SPOF-AWS-004 | High | R | `aws_rds_cluster` | Fewer than two `aws_rds_cluster_instance` resources reference the cluster through `cluster_identifier`. Skip when `engine_mode = "serverless"` (Serverless v1). Serverless v2 uses `provisioned` and has cluster instances, so it is checked. Skip Multi-AZ DB clusters (`engine` is `mysql` or `postgres`, or `db_cluster_instance_class` is set): RDS manages their three instances. Skip when the plan has no instances for the cluster at all, since they may be managed elsewhere. | X |
| SPOF-AWS-005 | High | R | `aws_elasticache_replication_group` | `automatic_failover_enabled` is false or absent (default `false`), or `multi_az_enabled` is false or absent. | |
| SPOF-AWS-006 | High | R | `aws_nat_gateway` | Exactly one NAT gateway exists in a VPC, it is zonal, and private subnets routed through it sit in two or more availability zones. A gateway with `availability_mode = "regional"` is multi-AZ and passes; the default is `zonal`. Skip if the subnet-to-route relationship cannot be resolved. | X |
| SPOF-AWS-007 | Medium | D | `aws_dynamodb_table` | No `point_in_time_recovery` block with `enabled = true` (absent block means disabled). A table whose only key is `LockID` passes: it is the lock table of a Terraform S3 backend and holds nothing to restore. | |
| SPOF-AWS-008 | Medium | C | `aws_autoscaling_group`, `aws_eks_node_group`, `aws_ecs_service` | ASG `min_size` < 2; node group `scaling_config.min_size` < 2; ECS service `desired_count` < 2 (default `0`). Skip ECS services with `scheduling_strategy = "DAEMON"`. For an ECS service targeted by an `aws_appautoscaling_target`, use that target's `min_capacity` instead of `desired_count`. | X |

#### Added after the first real scans

The first scan of real AWS states (2026-12-29) judged 2 of 240 resources: the accounts held networks, IAM, an organisation and S3 buckets, and no databases or compute. These rules cover the two resource types among them that carry a reliability risk.

| ID | Sev | Cat | Resource | Fails when | X |
|---|---|---|---|---|---|
| SPOF-AWS-009 | Medium | D | `aws_s3_bucket` | No `aws_s3_bucket_versioning` for the bucket (by reference, by bucket ID or by bucket name) has `versioning_configuration.status = "Enabled"`, `object_lock_enabled` is not true, and the bucket's own `versioning.enabled` is not true. That attribute is the deprecated inline block in a plan and the bucket's real setting in a state, so a bucket versioned from another project passes in a state. On a new bucket it is computed: when it is unknown and not written in the configuration, the S3 default (unversioned) applies. Skip when the bucket of an `aws_s3_bucket_versioning` cannot be resolved. | X |
| SPOF-AWS-010 | Medium | R | `aws_vpc_endpoint` | `vpc_endpoint_type` is `Interface` and the subnets of the endpoint (`subnet_ids`, plus `aws_vpc_endpoint_subnet_association`) are all in one availability zone. Other endpoint types pass; the default type is `Gateway`, which has no network interface. Two known zones pass whatever else is unknown. Otherwise skip when a subnet is not in the plan or state, when its zone is unknown, or when an association cannot be resolved. | X |

### Azure (`azurerm`)

**Not part of v0.1.0.** These eight rules are implemented and unit-tested in `internal/rules/azure`, but the package is not linked into the binary: they have not been verified on a real Azure codebase. `spofcheck rules` does not list them, `--provider azure` is refused with that explanation, and a report on input with `azurerm` resources says how many were not checked.

| ID | Sev | Cat | Resource | Fails when | X |
|---|---|---|---|---|---|
| SPOF-AZ-001 | Medium | R | `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine` | Neither `zone` nor `availability_set_id` nor `virtual_machine_scale_set_id` is set. | |
| SPOF-AZ-002 | High | R | `azurerm_linux_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set` | `zones` has fewer than two entries. | |
| SPOF-AZ-003 | High | R | `azurerm_postgresql_flexible_server`, `azurerm_mysql_flexible_server` | No `high_availability` block, or its `mode` is `SameZone` (survives a node failure but not a zone outage; say so in the message). Passes with `mode = "ZoneRedundant"`. | |
| SPOF-AZ-004 | Medium | D | `azurerm_postgresql_flexible_server`, `azurerm_mysql_flexible_server` | `geo_redundant_backup_enabled` is false or absent (default `false`). | |
| SPOF-AZ-005 | Medium | R | `azurerm_storage_account` | `account_replication_type` is `LRS`. The attribute is required; other values are `GRS`, `RAGRS`, `ZRS`, `GZRS`, `RAGZRS`. | |
| SPOF-AZ-006 | Medium | D | `azurerm_storage_account` | `account_kind` is not `FileStorage` (default `StorageV2`), and `blob_properties.versioning_enabled` is not true (default `false`), and there is no `blob_properties.delete_retention_policy`. | |
| SPOF-AZ-007 | Medium | S | `azurerm_key_vault` | `purge_protection_enabled` is false or absent. | |
| SPOF-AZ-008 | High | C | `azurerm_kubernetes_cluster` | `default_node_pool.zones` has fewer than two entries; or the pool can drop below two nodes (`min_count` < 2 when `auto_scaling_enabled` is true, otherwise `node_count` < 2); or `sku_tier` is `Free` or absent (default `Free`, no uptime SLA). One finding listing whichever apply. | |

### GCP (`google`)

| ID | Sev | Cat | Resource | Fails when | X |
|---|---|---|---|---|---|
| SPOF-GCP-001 | High | R | `google_sql_database_instance` | `settings.availability_type` is not `REGIONAL`. Skip for read replicas (`master_instance_name` set). | |
| SPOF-GCP-002 | High | D | `google_sql_database_instance` | `settings.backup_configuration.enabled` is not true. | |
| SPOF-GCP-003 | Medium | D | `google_sql_database_instance` | Backups enabled but point-in-time recovery is not (`point_in_time_recovery_enabled` for PostgreSQL and SQL Server, `binary_log_enabled` for MySQL; choose by `database_version`). | |
| SPOF-GCP-004 | Medium | S | `google_sql_database_instance` | `deletion_protection` is explicitly false. When true or unset the provider refuses to destroy the instance, so absent means pass. | |
| SPOF-GCP-005 | High | R | `google_container_cluster` | `location` is a zone rather than a region (zonal cluster, single control plane). If `node_locations` adds further zones the nodes are spread but the control plane is still single: fail with a message that says so. | |
| SPOF-GCP-006 | High | R | `google_redis_instance` | `tier` is `BASIC` or absent (default `BASIC`, a standalone instance). Passes with `STANDARD_HA`. | |
| SPOF-GCP-007 | Medium | D | `google_storage_bucket` | No `versioning` block with `enabled = true`, and soft delete is explicitly disabled (`soft_delete_policy.retention_duration_seconds = 0`). `soft_delete_policy` is computed: when the block is absent the service applies its own default (7 days), so absent means pass. Expect this rule to fire rarely. | |
| SPOF-GCP-008 | Medium | C | `google_compute_instance_group_manager`, `google_compute_region_instance_group_manager`, `google_container_node_pool` | Zonal instance group manager (any size); or regional manager with `target_size` < 2 and no autoscaler referencing it; or node pool whose total minimum is below two nodes. For node pools `node_count` and `autoscaling.min_node_count` are **per zone**, so multiply by the number of zones (`node_locations`, or the cluster's); `autoscaling.total_min_node_count` is already a total. Skip when the zone count cannot be determined. | X |

#### Added after the first real scans

The first scan of a real Google Cloud estate (2026-12-29) judged 27 of 1634 resources. These rules cover resource types it held in number and that the original catalogue did not look at. They have no equivalent on the other clouds yet.

| ID | Sev | Cat | Resource | Fails when | X |
|---|---|---|---|---|---|
| SPOF-GCP-009 | Medium | D | `google_compute_disk` | `resource_policies` is empty and no `google_compute_disk_resource_policy_attachment` in the plan names the disk (by reference, or by name and zone). On a new disk `resource_policies` is computed: when it is unknown and not written in the configuration, the attachments decide. Skip when an attachment's disk cannot be resolved. | X |
| SPOF-GCP-010 | Medium | R | `google_compute_instance` | In the `scheduling` block: `provisioning_model` is `SPOT`, or `preemptible` is true, or `automatic_restart` is false. An absent block passes (defaults: not preemptible, restart on). An unknown block is skipped. A `google_compute_instance` resource is by definition not managed by an instance group. | |
| SPOF-GCP-011 | Medium | R | `google_compute_instance` | Every `google_compute_instance` of the plan or state is in the same `zone`, including the case of a single machine. Passes when the machines span two or more zones. Skip when the machine's own zone is unknown or absent (the provider default is not in the plan), or when the known zones are all the same and another machine's zone is unknown. Machines of different stacks are never compared. | X |
| SPOF-GCP-012 | Medium | C | `google_container_node_pool` | `management.auto_repair` is false. An absent `management` block passes ("Enabled by default"). An unknown block, as on a node pool being created without one, is skipped. | |

### Kubernetes (`kubernetes`)

Added on 2026-12-29 at the maintainer's request. The same estate managed 28 Deployments and 2 StatefulSets through the Terraform `kubernetes` provider, in the same states as the cloud resources. This covers Terraform resources of that provider only. Kubernetes manifests and Helm charts stay out of scope.

| ID | Sev | Cat | Resource | Fails when | X |
|---|---|---|---|---|---|
| SPOF-K8S-001 | Medium | R | `kubernetes_deployment`, `kubernetes_deployment_v1`, `kubernetes_stateful_set`, `kubernetes_stateful_set_v1` | `spec.replicas` is 1 and no horizontal pod autoscaler in the plan targets the workload (same kind, name and namespace); or such an autoscaler has `min_replicas` below 2 (absent means 1), whatever `replicas` says. `replicas` is a string in this provider. Skip when it is unknown, absent or empty (the count is then decided outside the plan), when it is 0, or when it is 1 and an autoscaler's target cannot be read. Also skip when the resource block has several instances (`count` or `for_each`) with one replica each: they may be the members of one cluster that replicates at application level, as three single-replica StatefulSets did in the first real scan. | X |

### Equivalence across clouds

| Risk | AWS | Azure | GCP |
|---|---|---|---|
| Managed SQL database without failover | 001, 004 | 003 | 001 |
| Database backups | 002 | 004 | 002, 003 |
| Database or secret can be deleted by mistake | 003 | 007 | 004 |
| Cache without failover | 005 | planned | 006 |
| Compute confined to one zone | 006 | 001, 002 | 005 |
| Private access to a cloud service confined to one zone | 010 | none | none |
| Object or table data without recovery | 007, 009 | 005, 006 | 007 |
| Capacity of one | 008 | 008 | 008 |

Gaps in this table (for example Azure Redis, AWS EFS One Zone) are the first candidates for v0.2 and belong in `docs/ROADMAP.md`.

## Implementation notes

Corrections and decisions made while implementing the rules against the provider documentation on 2026-12-28. Where this section and a table above disagree, this section is what the code does.

### Computed arguments

Many arguments are computed by the provider when they are left out. On a resource that is being created, such an argument is missing from `planned_values` and marked in `after_unknown`: the plan says "unknown until apply" even though nobody wrote it. "Absent means fail" in the tables therefore applies to state input and to resources that already exist. On a new resource the check is skipped, with one exception:

- **SPOF-AWS-001** fails when `multi_az` is unknown and the configuration does not set it at all. RDS creates a single-AZ instance unless Multi-AZ is requested, so the answer is certain.

Arguments known to behave this way: `multi_az` and `backup_retention_period` (RDS), `availability_mode` and inline `route` (NAT gateway, route table), `point_in_time_recovery` (DynamoDB), `blob_properties` (storage account), `soft_delete_policy`, `versioning` and `node_locations` (Google). Extending the exception to other arguments is a v0.2 candidate; each one needs a documented service default.

### AWS

- `aws_db_instance` has no `cluster_identifier` argument. Aurora members are `aws_rds_cluster_instance` resources, so 001 and 002 have no cluster-member case.
- 002: the provider documents a default of `0` for `aws_db_instance`, but the argument is computed, so an omitted value on a new instance is skipped, not failed.
- 003 fails on a known problem even when the other argument is unknown. `skip_final_snapshot` is not checked on read replicas.
- 005: `multi_az_enabled` has no documented default; the provider schema defaults it to `false`. Replication groups that belong to a global datastore (`global_replication_group_id` set) are skipped.
- 006: when `availability_mode` is unknown, a gateway with `subnet_id` set is zonal. The rule passes as soon as a second NAT gateway exists in the same VPC. It does not follow the VPC main route table or `aws_default_route_table`.
- 008: `min_size = 0` and an omitted `desired_count` fail, as the table says. Scale-to-zero groups will be flagged; ignore them in `.spofcheck.yaml`.

### Azure

- 003 and 004 skip read replicas (`create_mode = "Replica"`).
- 006 skips `FileStorage` accounts. It passes as soon as versioning or a retention policy is known to be present.
- 007: `purge_protection_enabled` has no documented default; absent is treated as off.
- 008: `auto_scaling_enabled`, `node_count` and `min_count` have no documented default. An absent count is undecided, not a failure. `enable_auto_scaling` (azurerm before v4) is read when `auto_scaling_enabled` is absent.
- 001 passes when `availability_set_id` or `virtual_machine_scale_set_id` is unknown but refers to a resource in the plan.

### GCP

- 003: point-in-time recovery is on by default for the Enterprise Plus edition, and the edition itself has a version-dependent default. An absent `point_in_time_recovery_enabled` fails only when `settings.edition` is `ENTERPRISE`; otherwise it is skipped. For MySQL an absent `binary_log_enabled` fails. When backups are off the check is skipped, because SPOF-GCP-002 already reports it and a pass would raise the score.
- 005: an absent `location` is skipped (it falls back to the provider's region or zone).
- 007: a new bucket with neither block set is skipped in a plan, because both blocks are computed.
- 008: `target_size` defaults to `0`. For node pools, an absent `node_count` falls back to `initial_node_count`. A regional cluster without `node_locations` counts as at least two zones. An autoscaler with `mode = "OFF"` is ignored.

### Input: native state files and many projects at once

Added on 2026-12-28, after the first look at a real repository with about a hundred Terraform projects, one state each.

- `spofcheck scan` also reads a native `terraform.tfstate` file (format version 4), not only `terraform show -json` output. `examples/pull-states.sh` collects them with `terraform state pull`, which works whatever backend, bucket or account each project uses.
- `spofcheck scan` accepts a directory or several paths. Directories are searched for `*.tfstate` and `*.json`; `.terraform`, `.git` and `node_modules` are not entered. JSON files that are not Terraform plans or states are passed over in silence. A state file that cannot be read is named on stderr and does not stop the scan; named explicitly on the command line it is an error (exit code 2). A directory with nothing to scan is an error.
- Each file is a **stack**, named after its folder relative to the directory given (`prod/network/terraform.tfstate` is the stack `prod/network`). A file with a name that is not generic keeps it (`states/db.json` is `states/db`).
- Stacks are evaluated separately. Cross-resource rules never relate resources of different stacks, because addresses are unique only within one state. Following links across states is a v0.2 candidate.
- A scan of exactly one file behaves and prints exactly as before.
- In `.spofcheck.yaml`, an ignore entry may carry a `stack` pattern.
- JSON output, additive, `schema_version` stays 1: findings, skipped and ignored entries gain `"stack"`, and a top-level `"stacks"` array lists each stack with `name`, `resources_scanned`, `findings`, `skipped`, `ignored` and `score`. Both are absent for a single-file scan.

### Input: Terraform code

Added on 2026-12-29 at the maintainer's request, after the scans of a real estate showed what the state level costs a first-time user: credentials for every backend, a hundred state pulls, secrets on disk. A scan of the code needs none of that, and is now what `spofcheck scan <directory>` does. The plan and the state remain the levels that decide what code leaves open.

`internal/tfcode` reads `*.tf` files with `github.com/hashicorp/hcl/v2` and produces the same list of resources as a plan. The rules are not changed and do not know which input they run on.

- **What is evaluated.** Literals; variables with a default, or a value in `terraform.tfvars` or `*.auto.tfvars`; locals; the Terraform functions that only compute on their arguments; `count` and `for_each` over known values; modules with a relative `source`, and registry or Git modules that Terraform has downloaded (`.terraform/modules/modules.json`).
- **What is unknown.** Everything else: a variable without a value, a variable marked `sensitive`, an attribute of another resource, a data source, a module output, a function that reads the disk or the clock, a `dynamic` block. Unknown values are marked the way a plan marks values that are unknown until apply, so a rule skips them. Nothing is guessed.
- **What is absent.** An argument that is not written is absent, and the rule applies the provider default it documents. This is the same contract as for a plan, with one difference: arguments the provider computes are absent too, not unknown, because nothing has been asked of the provider.
- **References.** `Refs` holds the resources an unknown value refers to, followed through locals and through the arguments of a module call. A literal index (`aws_subnet.a[0]`) is kept. A reference to a variable, data source or module output is unresolved.
- **An undecided `count` or `for_each`.** The resource is read once, without an index, and marked `CountUnknown`: it stands for an unknown number of instances, possibly none. A rule that only reads the resource's own arguments still reports it, and the finding says what it rests on.
- **Modules that cannot be read.** They are listed in the report. Their resources are missing, so any rule that lists the resources of a project may be looking at an incomplete list.
- **No wrong finding from an incomplete answer.** For code input the engine hands each rule an index that notes when a lookup touched a resource with an undecided count, or listed resources while a module was unread. A rule that fails after such a lookup is reported as skipped, with that reason. A pass stays a pass: at worst a finding is missed.
- **What is not put in doubt.** Two cases are known not to bear on the resource being checked, and do not turn a finding into a skip (first real scan of a large AWS codebase, 2026-12-30: one private tagging module caused about 130 skips). (1) An unread module whose call is handed no resource of the project and no output of another module (only literals, `path`, variables, data sources) has nothing to attach to a resource outside it, so it does not affect a lookup of resources of another type than the one being checked. A lookup of the checked resource's own type counts its peers, and any unread module may hold some. What this accepts: a module that reaches a resource by a name written out in the module itself. (2) A resource with an undecided count that refers to other resources of the checked type and not to the checked one (an `aws_s3_bucket_versioning` for another bucket). An unresolved reference keeps the doubt.
- **Projects.** Below the directories given, a directory with `*.tf` files is a project when no other directory calls it as a module, and it configures a provider or a backend, or holds `.terraform`, `.terraform.lock.hcl` or `terraform.tfstate`, or was named on the command line. When nothing qualifies, every directory that is not called as a module is a project. One project named on the command line is a single scan; anything else is a scan of stacks.
- **Choosing the input.** `--input auto` (the default) reads code when the paths are directories that hold any, and plan and state files otherwise. `--input code` and `--input state` insist.
- **What the report says.** Text and Markdown end a code scan with a note: what was read, that variable values from the command line or a pipeline are not seen, how many checks were skipped, how to scan the state, and which modules were not read. Reasons for a skip speak of the code, not of a plan. The JSON output names the input in `"input"` and lists unread modules in `"unread_modules"`.
- **Type conversion.** Code has no provider schema, so `replicas = 1` is a number where the plan has the string `"1"`. The value helpers convert between strings, numbers and booleans the way Terraform does.
- **Known limits.** `*.tf.json` and override files are not read. Variable type constraints and validation are not applied. Module outputs are unknown, so a value that passes from one module to another through an output is not followed. `-var`, `-var-file` and `TF_VAR_` values are not seen, so a finding can rest on a default that a pipeline overrides.

### Output

- The JSON output follows the schema below exactly and has no footer field. Text and Markdown end with the one-line footer.
- The text report lists skipped checks and ignored findings with their reasons, above the score.
- Added on 2026-12-30, at the maintainer's request: `spofcheck scan` without a path reads the current directory. When stdout is a terminal and neither `--format` nor `--output` is given, scan prints one line with the number of high, medium and low findings, then `For the whole report check: spofcheck-report.md`, and writes the full Markdown report to `spofcheck-report.md` in the current directory. When stdout is not a terminal, or either flag is given, the behaviour is as before: nothing is written unless `--output` says so. Medium severity is orange on a 256-colour terminal and yellow otherwise.
- Changed on 2026-12-29, after the first scan of a real estate (94 stacks, 1662 resources, 4 findings) produced a report that was mostly rows of stacks nothing applied to. Text and Markdown now:
  - state coverage under the header: how many of the resources read are of a type a rule applies to;
  - carry a "What was checked" table: per rule, how many resources passed, failed (ignored findings count as failed here) and were skipped;
  - list only the stacks with a finding, a skipped check or an ignored finding, worst first, and count the others in one line, split into "passed every check that applied" and "contains nothing spofcheck checks".
- Findings of one stack with the same rule, severity and message are printed as one block (text) or one table row (Markdown) that lists every resource. Counts, score and JSON still have one finding per resource. Skipped checks of one stack with the same rule and reason are grouped the same way. Added after the second real scan printed the same four lines 39 times. Beyond ten resources the block lists the first ten and counts the rest; the JSON output lists all.
- `spofcheck inventory <paths>` lists every resource type in the input with its count and the IDs of the rules that apply. It prints type names and counts only.
- A stack whose name has `dev`, `development`, `test`, `tests`, `testing`, `qa`, `staging` or `stage` as a whole part (`cloud-dev/gke` yes, `devops/gke` no) is treated as a non-production environment. Its findings are reported after the production ones with a note that the choice may be deliberate there. Severity, score and exit code are not affected. A single-file scan has no stack name, so nothing is marked.
- In the JSON output a finding and a stack of such an environment carry `"non_production": true`, and the summary has `"non_production_findings"`.

## Acceptance criteria for v0.1.0

Checked on 2026-12-30. A ticked line is covered by a test in the repository or was run by hand that day; the two open lines under "Release" can only be ticked by the first release itself.

### Functional

- [x] `spofcheck scan` accepts plan JSON and state JSON and auto-detects which.
- [x] `spofcheck scan <directory>` reads Terraform code, with the limits under "Input: Terraform code". A value the code does not fix is a skipped check, never a finding.
- [x] Resources in nested modules are found, with full addresses.
- [x] Resources with planned action `delete` are ignored; data sources are ignored.
- [x] All rules of the catalogue implemented, each with fail, pass, skip and default-value tests. v0.1.0 ships the AWS, Google Cloud and Kubernetes rules (23); the eight Azure rules are implemented and held back.
- [x] Unknown values produce a skipped check, counted in the summary, never a finding.
- [x] `--format text|json|markdown`, `--output`, `--fail-on`, `--config`, `--provider` behave as in the README.
- [x] `spofcheck rules` lists every rule; `spofcheck explain <ID>` prints rationale, remediation and references.
- [x] `.spofcheck.yaml` supports `ignore` (rule + resource glob + mandatory reason) and `severity` overrides. An ignore without a reason is a config error.
- [x] Ignored findings are listed in the summary with their reason.
- [x] Resilience score per category and overall, as defined in CLAUDE.md.
- [x] Exit codes 0, 1, 2 as documented.

### Quality

- [x] One clean fixture per cloud yields zero findings.
- [x] Golden tests for every fixture in every format.
- [x] `make check` passes on Linux. macOS and Windows: the code compiles for both in CI and binaries are published, but the tests have not run there; see `docs/ROADMAP.md`.
- [x] Scanning a plan with 2,000 resources takes under two seconds on a laptop.
- [x] The binary imports neither `net/http` nor any cloud SDK. Enforce with a test that inspects `go list -deps`.

### Trust

- [x] No attribute values are printed other than those a rule evaluated.
- [x] A fixture containing sensitive values produces output containing none of them (tested).
- [x] Malformed or truncated input yields exit code 2 and a message explaining how to produce valid input. No panics.

### Release

- [x] Every command and flag shown in README.md works exactly as written.
- [x] GoReleaser builds linux, darwin and windows on amd64 and arm64 (a local snapshot build on 2026-12-30 produced all six archives and the checksums).
- [ ] `examples/github-actions.yml` runs against a sample plan.

## JSON output schema (v1)

```json
{
  "schema_version": 1,
  "tool": { "name": "spofcheck", "version": "0.1.0" },
  "input": "plan",
  "summary": {
    "resources_scanned": 47,
    "providers": ["aws", "azurerm"],
    "findings": { "high": 2, "medium": 1, "low": 0 },
    "non_production_findings": 0,
    "skipped": 2,
    "ignored": 1,
    "score": {
      "overall": 62,
      "redundancy": 48,
      "data_protection": 71,
      "change_safety": 80,
      "capacity": 55
    }
  },
  "findings": [
    {
      "rule_id": "SPOF-AWS-001",
      "severity": "high",
      "category": "redundancy",
      "provider": "aws",
      "resource": "aws_db_instance.orders",
      "message": "RDS instance is not Multi-AZ. An availability zone outage takes the database down.",
      "remediation": "Set multi_az = true",
      "references": ["https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/Concepts.MultiAZ.html"]
    }
  ],
  "skipped": [
    { "rule_id": "SPOF-AWS-008", "resource": "aws_autoscaling_group.web", "reason": "min_size is unknown until apply" }
  ],
  "ignored": [
    { "rule_id": "SPOF-AWS-001", "resource": "aws_db_instance.dev_main", "reason": "Dev database, accepted risk" }
  ]
}
```

A category score is `null` when no checks applied.

Fields beyond the example, all additive within `schema_version` 1:

- `input` is `"code"`, `"plan"` or `"state"`, or `"mixed"` when a scan of several inputs read more than one kind.
- `unread_modules` lists the module calls a code scan could not read. It is absent when there are none.
- `non_production` is `true` on a finding, and on an entry of `stacks`, whose stack is named as a development, test or staging environment. It is absent otherwise. `summary.non_production_findings` counts those findings.
