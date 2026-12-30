# Roadmap

Ideas that are out of scope for the MVP. Nothing here is a promise.

## In the pipeline

Built, but not yet verified the way the rest is. These come before new features.

- **Azure rules.** Eight Azure rules (SPOF-AZ-001 to 008) are written, in `internal/rules/azure`, and pass their tests on written examples. They are not part of v0.1.0: they have not been run on a real Azure codebase and compared with what is deployed, as the AWS, Google Cloud and Kubernetes rules have. They ship when that is done. Until then Azure resources are counted, and the report says they were not checked.
- **macOS and Windows.** Binaries are published for both, built on Linux. The test suite has not run on either (the hosted macOS runners did not pick the job up). Run the tests and a scan on both.

## Decisions to revisit

- **The score formula.** The score is the weighted share of applicable checks that pass. On the first large scan (820 projects) most stacks with a finding scored 0, because a stack where one check applies and fails has nothing passing to weigh against it. That is the formula as specified, but a column of zeros says less than the findings do. Options to weigh for the next release: score only stacks with a minimum number of checks, show "1 of 1 checks failed" instead of a number for small stacks, or weigh by resources checked. Changing it changes every reported score, so it needs a decision, not a patch.
- **Rule for log buckets.** SPOF-AWS-009 reports access-log and flow-log buckets without versioning like any other bucket. For logs that may be a deliberate choice; today the answer is the `ignore` list.
- **Unpinned modules.** A module without a pinned version (`?ref=master`, no `version`) can change under a project without a change in the project. It is a change-safety risk that needs no network to detect. Checking for newer releases of a module is out of scope: it needs network access, and tools such as Renovate and Dependabot do it.

## Rules: first candidates for v0.2

Gaps in the equivalence table of `docs/MVP_SPEC.md`:

- **Azure:** Redis cache without failover (the "cache without failover" row has no Azure rule yet).
- **AWS:** EFS file systems using One Zone storage.

Other ideas:

- **AWS:** load balancers in a single subnet; Auto Scaling groups confined to one availability zone; EBS volumes without snapshots.
- **Azure:** SQL databases without zone redundancy; resources without a management lock.
- **Google Cloud:** GKE clusters without a maintenance window.

## Known limits of the MVP rules

- Treat more computed arguments as "omitted means the service default" where the default is documented (see "Computed arguments" in `docs/MVP_SPEC.md`).
- NAT gateways: follow the VPC main route table and `aws_default_route_table`; check that each zone routes through its own gateway.
- Google regional instance groups pinned to one zone through `distribution_policy_zones`; the default node pool of a GKE cluster.
- Azure `edge_zone` on virtual machines and scale sets.

## Features

- SARIF output for code scanning dashboards.
- Code scans: follow module outputs; read `*.tf.json` and override files; take `-var-file` on the command line; say in a finding when it rests on the default of a variable.
- A Homebrew tap and a container image.
- Custom rules.
