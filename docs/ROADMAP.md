# Roadmap

Ideas that are out of scope for the MVP. Nothing here is a promise.

## In the pipeline

Built, but not yet verified the way the rest is. These come before new features.

- **Azure rules on real code.** The eight Azure rules pass their tests on written examples. They have not been run on a real Azure codebase and compared with what is deployed, as the Google Cloud, AWS and Kubernetes rules have.
- **macOS and Windows.** Tests run on Linux only. Run the test suite and a scan on macOS and Windows, then publish binaries for them.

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
