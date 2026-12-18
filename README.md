# Atlas Panel

**Your entire Linux server. One simple dashboard.**

Manage services, browse files, monitor resources, access the terminal and undo supported changes — all from your browser.

Open source · Self-hosted · Single binary · [MIT](LICENSE)

[Watch the 22-second demo](docs/media/atlas-demo-en.mp4?raw=true) · [Try it on a Linux VM](#try-atlas) · [Türkçe](README.tr.md)

[![Atlas Panel showing an undo preview for a systemd service](docs/media/atlas-demo.jpg)](docs/media/atlas-demo-en.mp4?raw=true)

The demo follows one real workflow. Stop a test service, find the action in the activity log and restore its previous state.

## What you can do

- **Run the server.** Check CPU, memory, disk and network usage. Start, stop, restart, enable or disable systemd units.
- **Work with files and a shell.** Browse, edit and transfer files through an account-specific Linux workspace. Open a browser terminal with that account’s Linux identity.
- **Review and recover.** See which account made a change. Preview and undo supported file or service actions, including a folder copy recorded as one batch.

Atlas packages Go, SQLite and the web interface in one executable. The panel runs with limited privileges, and a separate helper handles systemd and workspace operations over a signed Unix socket. Service changes require time-limited root mode. [Engineering map](docs/engineering-map.md)

## Try Atlas

Use a Linux test VM with systemd. Build from the repository root with **Go 1.26.12 or newer**. Linux file workspaces require **Landlock ABI 3 or newer**.

```sh
scripts/build.sh
sudo scripts/install.sh
sudo cat /run/atlas-panel-setup/setup.token
```

Read the code in a private terminal. It expires after 15 minutes and is removed on use. If setup is incomplete, run `sudo systemctl restart atlas-panel` to replace it.

Open the VM’s HTTPS address on port `2024`. Use the one-time setup code from this file to create the first administrator. Atlas generates a self-signed certificate by default. Access the panel over a private network or VPN. [Installation and recovery guide](KURULUM.md) · [Example configuration](config.example.yaml)

## Preview status

Atlas is in early preview. The current milestone is stabilization: reproduce defects, preserve working workflows and verify changes before expanding the feature set. Use a disposable VM for evaluation.

New file copies, ZIP creation and archive extraction record the content written by the operation. Default Undo stops if that content has changed. Older create records without a usable content digest also stop with a conflict; they are never treated as proof that deletion is safe. Force is an explicit override. Undo does not replace backups or provide an atomic transaction against concurrent external filesystem changes.

## Contribute

Maintained by [s222-5](https://github.com/s222-5). Reproductions, documentation corrections and focused regression tests are useful contributions. Include the commit you tested and the environment you used so another contributor can repeat your result. English and Turkish reports are welcome.

[Contributing guide](CONTRIBUTING.md) · [Starter tasks](docs/starter-issues.md) · [Open issues](https://github.com/s222-5/atlas-panel/issues) · [Verification](docs/VERIFICATION.md) · [Security reporting](SECURITY.md)

### AI-assisted development

If you use a coding assistant, choose a [task guide](AGENTS.md#task-guides) and find the relevant code and tests in the [engineering map](docs/engineering-map.md). For example, if a stopped service disappears from the list, use the [repair guide](.agents/skills/atlas-repair/SKILL.md) to reproduce it in a test and verify the fix on a disposable Linux VM.

[Optional local checks](docs/atlas-agent-guardrails.md) · [Developer guide in Turkish](ATLAS_DEVELOPER_AND_AI_GUIDE.md)

## License

Atlas's first-party code is available under the [MIT License](LICENSE). Bundled dependencies retain their own licenses; see [third-party notices](THIRD_PARTY_NOTICES.md).
