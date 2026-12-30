# Security

## Reporting a problem

Please report a security problem in private, not in a public issue: open the repository's **Security** tab on GitHub and choose **Report a vulnerability**, or write to security@cloudtech.engineering. You will get an answer within a few working days.

Things that count as a security problem in `spofcheck`:

- the tool makes a network connection, or reads credentials or environment variables that hold them;
- a report prints a value that Terraform marks as sensitive, or more of a resource than the attributes a rule evaluated;
- a crafted input file makes the tool write outside the report file, or run something.

A rule that reports something wrong, or misses something, is a bug and not a security problem. Please open a normal issue for it.

## What the tool does, so you can check it

- It reads the files and directories you name. It writes one file: the report.
- It imports no HTTP client and no cloud SDK. A test (`TestNoNetworkOrCloudSDK`) fails the build if one is added.
- It runs no other program, Terraform included.

## Supported versions

The latest release gets fixes.
