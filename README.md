# Atlas Panel

**Your entire Linux server. One simple dashboard.**

Atlas is a self-hosted web panel for a single Linux server. Check resource usage, manage systemd services, edit files and open a terminal from your browser.

[Download v0.1.0-preview.1](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) · [Watch the 22-second demo](docs/media/atlas-demo-en.mp4?raw=true) · [Install](#try-atlas) · [Türkçe](README.tr.md)

[![Previewing a service change in the Atlas activity log](docs/media/atlas-demo.jpg)](docs/media/atlas-demo-en.mp4?raw=true)

**Stopped the wrong service?** Find the event in the activity log, check who stopped it and preview what **Undo** will do. Confirm to start it again. Service changes require time-limited root mode.

Undo also works for supported file operations. If someone edits a copied file, Atlas stops by default before removing it. Keep backups. Undo cannot reverse terminal commands.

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

[Installation and recovery (Turkish)](KURULUM.md) · [Configuration](config.example.yaml) · [Contributing](CONTRIBUTING.md) · [Architecture](docs/engineering-map.md) · [AI coding guides](AGENTS.md#task-guides) · [Verification](docs/VERIFICATION.md)

[MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
