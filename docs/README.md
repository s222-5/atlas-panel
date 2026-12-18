# Atlas Panel documentation

[Türkçe](README.tr.md)

## Run Atlas

- [Copy the installation prompt for an AI assistant](install.md#install-with-an-ai-assistant)
- [Quick start](../README.md#try-atlas) · [Türkçe kurulum](../README.tr.md#atlası-dene)
- [Full installation guide](install.md) · [Kurulum ve kurtarma](../KURULUM.md)
- [Compare Cockpit, Webmin, 1Panel and Atlas](#which-panel-fits-your-workflow)
- [Configuration example](../config.example.yaml)
- [Security and private reporting](../SECURITY.md)
- [Release history](../CHANGELOG.md)

## Understand the implementation

- [Architecture and request paths](engineering-map.md) links each subsystem to its code and tests.
- [Developer reference](development.md) covers processes, permissions, [API routes](development.md#5-api-map) and storage.
- [Verification](VERIFICATION.md) covers CI, browser fixtures and Linux acceptance checks.
- [Performance protocol](PERFORMANCE.md) describes how to repeat a measurement on a test host.

## Contribute

- [Local setup and pull requests](../CONTRIBUTING.md) · [Starter tasks](starter-issues.md)
- [Browser tests](../e2e/README.en.md) · [Frontend dependencies](vendor-prepare.en.md)
- [Coding assistant instructions](../AGENTS.md) · [Optional local checks and hooks](atlas-agent-guardrails.md)

## Release and review

- [Preview walkthrough](preview-0.1.0.md) · [Third-party notices](../THIRD_PARTY_NOTICES.md)
- [Stabilization](STABILIZATION.md) · [Source analysis](SOURCE_ANALYSIS.md) · [Security review](SECURITY_ANALYSIS.md)
- [Pull request template](../.github/pull_request_template.md) · [Claude instructions](../CLAUDE.md)

## Which panel fits your workflow?

| Task | Where to start |
| --- | --- |
| Manage several hosts and investigate service logs | **Cockpit** can [connect to other hosts over SSH](https://docs.cockpit-project.org/cockpit-guide/latest/guide/multi-host.html) when enabled and displays the [systemd journal](https://docs.cockpit-project.org/cockpit-guide/latest/guide/feature-journal.html). Atlas manages one host. |
| Investigate an administrator’s actions | **[Webmin](https://webmin.com/docs/modules/webmin-actions-log/)** filters actions by user, module and date. Detailed file changes require file logging to have been enabled beforehand. |
| Install applications and restore application backups | **[1Panel](https://1panel.pro/docs/v2/user_manual/appstore/installed/)** manages installed applications and restores backups at the application level. |
| Reverse one recorded change | **Atlas** links supported service and file operations to their activity entries. When undoing a copy, it checks for later edits before deleting the file. |

## Technical overview

| Component | How it works |
| --- | --- |
| [Panel and helper](engineering-map.md) | The Go panel serves the embedded UI over HTTPS. A separate privileged helper handles systemd requests over a Unix socket with signed messages. The panel checks the account’s root session. The helper requires the signed request to carry the root-mode flag. |
| [Activity and recovery](engineering-map.md#state-and-lifecycle) | SQLite stores hash-linked audit entries and undo metadata. Atlas stores file contents separately and links each undo entry to the original action. |
| [Account isolation](engineering-map.md#identity-and-privileges) | File workers and terminal shells run as the account’s Linux user, even in root mode. Landlock restricts the file worker. That restriction does not extend to the shell. |

[Configuration](../config.example.yaml) · [API and storage guide](development.md) · [Tests and verification](VERIFICATION.md)
