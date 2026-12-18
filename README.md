# <img src="docs/media/atlas-logo.png" width="44" height="44" alt="" align="absmiddle"> Atlas Panel

**A self-hosted Linux server panel with undo built into the activity log.**

[Quick start](#try-atlas) · [Technical overview](#technical-overview) · [Architecture](docs/engineering-map.md) · [Download preview](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) · [Türkçe](README.tr.md)

Monitor resource usage, manage systemd services, edit files and open a terminal on one Linux server from your browser.

## Was the wrong service stopped? Who stopped it?

Say your website goes down during maintenance. You find `nginx.service` inactive. If someone stopped it through Atlas, a superuser can see which account stopped it and when. Other users see their own activity.

Open **Undo** on that entry, check the service name in the preview and confirm to start it again. Changing service state requires time-limited root mode.

![Atlas asking for confirmation before undoing a service change on a test server](docs/media/atlas-demo.jpg)

**What if someone edited a file after you copied it?** Undoing the copy would delete their work. Atlas checks the file against the content it recorded during the copy. If the contents differ, Atlas stops by default. It checks again when you confirm.

Undo covers supported panel actions only. It cannot reverse shell commands. Keep separate backups.

[Watch the 22-second service demo](docs/media/atlas-demo-en.mp4?raw=true)

## Technical overview

| Component | How it works |
| --- | --- |
| [Panel and helper](docs/engineering-map.md) | The Go panel serves the embedded UI over HTTPS. A separate privileged helper handles systemd requests over a Unix socket with signed messages. Both processes check root mode. |
| [Activity and recovery](docs/engineering-map.md#state-and-lifecycle) | SQLite stores hash-linked audit entries and undo metadata. Atlas stores file contents separately and links each undo entry to the original action. |
| [Account isolation](docs/engineering-map.md#identity-and-privileges) | File workers and terminal shells run as the account’s Linux user, even in root mode. Landlock restricts the file worker. That restriction does not extend to the shell. |

[Configuration](config.example.yaml) · [API and storage guide (Turkish)](ATLAS_DEVELOPER_AND_AI_GUIDE.md) · [Tests and verification](docs/VERIFICATION.md)

## Try Atlas

Use a **disposable x86-64 Linux VM** with systemd on a private network or VPN. File workspaces require Landlock ABI 3 or newer. This preview is for testing. Keep production data off the VM. Use separate accounts because root mode applies across sessions for the same account.

1. Download the package ending in **linux-amd64.tar.gz** and its **.sha256** file from [release assets](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1). The package includes the executable and installer. No Go installation is needed.
2. Run these commands in the directory containing both files.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
sha256sum -c "$pkg.tar.gz.sha256" &&
tar -xzf "$pkg.tar.gz" &&
cd "$pkg" &&
sudo bash scripts/install.sh
```

The installer creates the `atlas-panel` system account and starts the panel and its privileged helper. To create the first administrator, read the one-time code in a private terminal.

```sh
sudo cat /run/atlas-panel-setup/setup.token
```

Open `https://<server-ip>:2024` and enter the code within 15 minutes. Atlas uses a self-signed certificate by default. If the code expires before setup is complete, run `sudo systemctl restart atlas-panel` and read the new code.

<details>
<summary>Build from source instead</summary>

With Go 1.26.12 or newer, run from the repository root on the VM. Then follow the first administrator steps above.

```sh
scripts/build.sh
sudo scripts/install.sh
```

</details>

## Feedback and development

[Report a bug](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) in English or Turkish with your Atlas version, Linux distribution and steps to reproduce. [Report security issues privately](SECURITY.md).

[Installation and recovery (Turkish)](KURULUM.md) · [Contributing](CONTRIBUTING.md) · [AI coding guides](AGENTS.md#task-guides)

[MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
