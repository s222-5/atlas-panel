# Security policy

[Türkçe](SECURITY.tr.md)

Atlas Panel is an early preview. Security fixes target the current development branch; no stable release or long-term support series is claimed. Use a disposable Linux VM for evaluation and follow the private-network guidance in the README.

## Report a suspected vulnerability

Check the repository's [Security advisories](https://github.com/s222-5/atlas-panel/security/advisories) page. If **Report a vulnerability** is available, use it for a private report. That button depends on the repository setting; this document does not enable private reporting.

If the private form is unavailable, open an issue titled **Request for a private security contact**, without exploit details, logs, credentials or sensitive paths. Wait for the maintainer to establish a private channel before sharing those details. Ordinary non-sensitive bugs can use the bug-report template.

In a private report, include the tested commit, Linux and kernel versions, configuration assumptions, expected and actual effects, and a minimal reproduction using synthetic accounts and disposable data. Explain the affected permission or data boundary. Redact secrets and personal information.

Report review is best effort. There is no guaranteed response time, bounty or backport commitment. Public disclosure of a confirmed issue should be coordinated with its fix and affected versions.

## What has been verified

See the [verification guide](docs/VERIFICATION.md) and [security review plan](docs/SECURITY_ANALYSIS.md). Automated fixture tests do not establish production isolation, an independent security audit or protection against every concurrent filesystem race.
