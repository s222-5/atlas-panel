# <img src="docs/media/atlas-logo.png" width="44" height="44" alt="" align="absmiddle"> Atlas Panel

**A self-hosted Linux server panel with undo built into the activity log.**

[Install](docs/install.md) · [Compare panels](#which-panel-fits-your-workflow) · [Technical overview](#technical-overview) · [Architecture](docs/engineering-map.md) · [Türkçe](README.tr.md)

Monitor resource usage, manage systemd services, edit files and open a terminal on one Linux server from your browser.

## Was the wrong service stopped? Who stopped it?

Say your website goes down during maintenance. You find `nginx.service` inactive. If someone stopped it through Atlas, a superuser can see which account stopped it and when. Other users see their own activity.

Open **Undo** on that entry, check the service name in the preview and confirm to start it again. Changing service state requires time-limited root mode.

![Atlas asking for confirmation before undoing a service change on a test server](docs/media/atlas-demo.jpg)

**What if someone edited a file after you copied it?** Undoing the copy would delete their work. Atlas checks the file against the content it recorded during the copy. If the contents differ, Atlas stops by default. It checks again when you confirm.

Undo covers supported panel actions only. It cannot reverse shell commands. Keep separate backups.

[Watch the 22-second service demo](docs/media/atlas-demo-en.mp4?raw=true)

## Which panel fits your workflow?

| Task | Where to start |
| --- | --- |
| Manage several hosts and investigate service logs | **Cockpit** can [connect to other hosts over SSH](https://docs.cockpit-project.org/cockpit-guide/latest/guide/multi-host.html) when enabled and displays the [systemd journal](https://docs.cockpit-project.org/cockpit-guide/latest/guide/feature-journal.html). Atlas manages one host. |
| Investigate an administrator’s actions | **[Webmin](https://webmin.com/docs/modules/webmin-actions-log/)** filters actions by user, module and date. Detailed file changes require file logging to have been enabled beforehand. |
| Install applications and restore application backups | **[1Panel](https://1panel.pro/docs/v2/user_manual/appstore/installed/)** manages installed applications and restores backups at the application level. |
| Reverse one recorded change | **Atlas** links supported service and file operations to their activity entries. When undoing a copy, it checks for later edits before deleting the file. |

## Try Atlas

[Step-by-step installation and troubleshooting](docs/install.md) · [Download the preview](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1)

Use a disposable **x86-64 Linux VM with systemd and Landlock ABI 3+** on a private network or VPN. The package requires no Go installation. Keep production data off this preview.

1. Connect over SSH and verify the package checksum.
2. Bind Atlas to loopback before first startup and run the installer.
3. Verify the certificate through the SSH tunnel. Use the one-time setup code within 15 minutes to create the first administrator.

Use separate accounts. Root mode applies across sessions of the same account.

## Technical overview

| Component | How it works |
| --- | --- |
| [Panel and helper](docs/engineering-map.md) | The Go panel serves the embedded UI over HTTPS. A separate privileged helper handles systemd requests over a Unix socket with signed messages. Both processes check root mode. |
| [Activity and recovery](docs/engineering-map.md#state-and-lifecycle) | SQLite stores hash-linked audit entries and undo metadata. Atlas stores file contents separately and links each undo entry to the original action. |
| [Account isolation](docs/engineering-map.md#identity-and-privileges) | File workers and terminal shells run as the account’s Linux user, even in root mode. Landlock restricts the file worker. That restriction does not extend to the shell. |

[Configuration](config.example.yaml) · [API and storage guide (Turkish)](docs/development.tr.md) · [Tests and verification](docs/VERIFICATION.md)

## Feedback and development

[Report a bug](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) in English or Turkish with your Atlas version, Linux distribution and steps to reproduce. [Report security issues privately](SECURITY.md).

[Installation and recovery (Turkish)](KURULUM.md) · [Contributing](CONTRIBUTING.md) · [Documentation](docs/README.md)

[MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
