# Atlas Panel

**Run your Linux server from the browser. See what changed. Undo supported actions.**

Atlas Panel is a self-hosted dashboard for a single Linux server. Check system health, manage systemd services, edit files and open a terminal from one place. When a change needs to be reversed, the activity log shows who made it and lets you preview what Undo will affect.

[Watch the 22-second demo](docs/media/atlas-demo-en.mp4?raw=true) · [Try it on a Linux VM](#try-atlas) · [Türkçe](README.tr.md)

[![Atlas Panel showing an undo preview for a systemd service](docs/media/atlas-demo.jpg)](docs/media/atlas-demo-en.mp4?raw=true)

The demo follows one real workflow. Stop a test service, find the action in the activity log and restore its previous state.

## What you can do

- **Run the server.** Check CPU, memory, disk and network usage. Start, stop, restart, enable or disable systemd units.
- **Work with files and a shell.** Browse, edit and transfer files through an account-specific Linux workspace. Open a browser terminal with that account’s Linux identity.
- **Review and recover.** See which account made a change. Preview and undo supported file or service actions, including a folder copy recorded as one batch.

Atlas packages Go, SQLite and the web interface in one executable. The panel runs with limited privileges, and a separate helper handles systemd and workspace operations over a signed Unix socket. Service changes require time-limited root mode. [Engineering map](docs/engineering-map.md)

## Try Atlas

Use a Linux test VM with systemd. Build from the repository root with **Go 1.26 or newer**. Linux file workspaces require **Landlock ABI 3 or newer**.

```sh
scripts/build.sh
sudo scripts/install.sh
sudo journalctl -u atlas-panel -n 50 --no-pager
```

Open the VM’s HTTPS address on port `2024`. Use the one-time setup code from the panel log to create the first administrator. Atlas generates a self-signed certificate by default. Access the panel over a private network or VPN. [Installation and recovery guide](KURULUM.md) · [Example configuration](config.example.yaml)

## Preview status

For batch undo of copies and extracted archives, Atlas tracks created paths. It can miss edits made to those files later. Review the affected paths and keep copies of edited files before confirming a batch undo.

To try a workflow or contribute a fix, start with the local development guide or one of the proposed tasks. [Contributing](CONTRIBUTING.md) · [Starter tasks](docs/starter-issues.md) · [Playwright tests](e2e/README.md)
